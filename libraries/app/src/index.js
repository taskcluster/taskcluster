import express from 'express';
import _ from 'lodash';
import debugFactory from 'debug';
const debug = debugFactory('base:app');
import assert from 'node:assert';
import http from 'node:http';
import sslify from 'express-sslify';
import hsts from 'hsts';
import { v4 } from 'uuid';
import { loadVersion } from '@taskcluster/lib-api';

/**
 * Attach trace headers to requests. This is exported
 * to be used in web-server as well sice it doesn't use
 * lib-app.
 *
 * @param {import('express').Request & Record<string, any>} req
 * @param {import('express').Response} res
 * @param {import('express').NextFunction} next
 */
export const traceMiddleware = (req, res, next) => {
  let traceId;
  if (req.headers['x-taskcluster-trace-id']) {
    traceId = req.headers['x-taskcluster-trace-id'];
  } else {
    traceId = v4();
  }
  req.traceId = traceId;
  req.requestId = v4();
  res.setHeader('x-for-trace-id', traceId);
  res.setHeader('x-for-request-id', req.requestId);
  next();
};

let listenersAdded = false;

// How long to wait, after SIGTERM, for in-flight requests to finish before
// closing their connections anyway.
//
// This has to fit in what Kubernetes leaves us after SIGTERM:
// terminationGracePeriodSeconds (210s) minus the preStop hook (`sleep 120`),
// both set in the deployment's helm chart (taskcluster/k8s/taskcluster/values.yaml
// in webservices-infra), so 90s before SIGKILL. 60s keeps a margin, so the
// process exits on its own (and logs it) rather than being killed mid-response.
// If either of those values changes, revisit this one.
const GRACEFUL_SHUTDOWN_TIMEOUT_MS = 60 * 1000;

/**
 * Create server; this becomes a method of the `app` object, so `this`
 * refers to an Express app.
 */
const createServer = function () {
  // 404 Error handler
  this.use((_req, res, _next) => {
    res.setHeader('Content-Type', 'application/json');
    res.status(404).json({ error: 'Not found' });
  });

  let server;
  let terminating;

  function shutdown() {
    if (terminating || !server) {
      debug('Already terminating or server not started');
      return terminating;
    }

    terminating = true;
    debug('Shutting down server');

    server.getConnections((err, count) => {
      if (err) {
        debug('Error getting connections', err);
        return;
      }
      debug(`Connections open: ${count}`);
    });
    server.terminate({ gracefulTimeoutMs: GRACEFUL_SHUTDOWN_TIMEOUT_MS }).then(() => {
      debug('Server terminated');
      process.exit(0);
    });
  }

  if (!listenersAdded) {
    listenersAdded = true;
    process.on('SIGTERM', shutdown);
    process.on('SIGINT', shutdown);
  }

  return new Promise((accept, reject) => {
    // Launch HTTP server
    server = http.createServer(this);

    server.app = this;

    // Add a little method to help kill the server. With `gracefulTimeoutMs`,
    // requests in progress get that long to finish; otherwise all connections
    // are closed immediately.
    server.terminate = ({ gracefulTimeoutMs = 0 } = {}) => {
      debug('Terminating server');
      this.locals.shutdownController.abort();

      // tell existing connections to close
      server.on('request', (req, res) => {
        if (!res.headersSent) {
          res.setHeader('Connection', 'close');
        }
        res.on('finish', () => req.socket.destroy());
      });

      return new Promise((accept, _reject) => {
        server.close(accept);

        if (!gracefulTimeoutMs) {
          // force-close all open connections so the port is released immediately;
          // called after server.close per Node.js docs to avoid race conditions
          // where new connections arrive between the two calls
          server.closeAllConnections();
          return;
        }

        // close keep-alive connections as they go idle
        const idleSweep = setInterval(() => server.closeIdleConnections(), 1000);
        const forceClose = setTimeout(() => {
          debug(`Connections still open after ${gracefulTimeoutMs}ms; closing them`);
          server.closeAllConnections();
        }, gracefulTimeoutMs);
        server.once('close', () => {
          clearInterval(idleSweep);
          clearTimeout(forceClose);
        });
      }).then(() => {
        debug(`Server terminated on port ${this.get('port')}`);
      });
    };

    // Handle errors
    server.once('error', reject);

    // Listen
    server.listen(this.get('port'), () => {
      debug(`Server listening on port ${this.get('port')}`);
      accept(server);
    });

    // let reverse proxies and load balancer enough time to read the response
    debug(`Setting keepAliveTimeout to ${this.get('keepAliveTimeout')} seconds`);
    server.keepAliveTimeout = this.get('keepAliveTimeout') * 1000;
  });
};

/**
 * Create express application.  See the README for docs.
 *
 * @param {object} options
 * @param {number} options.port
 * @param {string} options.env
 * @param {boolean} options.forceSSL
 * @param {boolean} options.forceHSTS
 * @param {boolean} options.trustProxy
 * @param {object[]} options.apis
 * @param {boolean} [options.contentSecurityPolicy]
 * @param {boolean} [options.robotsTxt]
 * @param {number|string} [options.keepAliveTimeoutSeconds]
 * @param {string} [options.rootDocsLink] - deprecated
 * @param {object} [options.docs] - deprecated
 * @returns {Promise<import('express').Express>}
 */
export const App = async options => {
  assert(options, 'options are required');
  _.defaults(options, {
    contentSecurityPolicy: true,
    robotsTxt: true,
  });
  assert(typeof options.port === 'number', 'Port must be a number');
  assert(options.env === 'development' || options.env === 'production', 'env must be production or development');
  assert(options.forceSSL !== undefined, 'forceSSL must be defined');
  assert(options.trustProxy !== undefined, 'trustProxy must be defined');
  assert(options.apis, 'Must provide an array of apis');
  assert(
    options.keepAliveTimeoutSeconds !== '' || typeof options.keepAliveTimeoutSeconds === 'number',
    'keepAliveTimeout must be a number'
  );
  assert(!options.rootDocsLink, '`rootDocsLink` is no longer allowed');
  assert(!options.docs, '`docs` is no longer allowed');

  // This mitigates the issue with reverse proxy and Load Balancer,
  // where connections are being closed before response is sent.
  // This timeout should be larger than downstream's timeout
  const DEFAULT_KEEP_ALIVE_TIMEOUT_SECONDS = 90;

  // Create application
  const app = express();
  app.set('port', options.port);
  app.set('env', options.env);
  app.set('json spaces', 2);
  app.set('keepAliveTimeout', options.keepAliveTimeoutSeconds || DEFAULT_KEEP_ALIVE_TIMEOUT_SECONDS);

  // ForceSSL if required suggested
  if (options.forceSSL) {
    app.use(
      sslify.HTTPS({
        trustProtoHeader: options.trustProxy,
      })
    );
  }

  // When we force SSL, we also want to set the HSTS header file correctly.  We
  // also want to allow testing code to check for the HSTS header being
  // generated correctly without having to generate an SSL cert and key and
  // have express listen on ssl
  if (options.forceSSL || options.forceHSTS) {
    app.use(
      hsts({
        maxAge: 1000 * 60 * 60 * 24 * 90,
        force: true,
      })
    );
  }

  if (options.contentSecurityPolicy) {
    // if you're loading HTML from an API, you're doing it wrong..
    app.use((_req, res, next) => {
      res.setHeader(
        'Content-Security-Policy',
        "default-src 'none'; base-uri 'none'; frame-ancestors 'none'; report-uri /__cspreport__"
      );
      next();
    });
  }

  if (options.trustProxy) {
    app.set('trust proxy', true);
  }

  // keep cheap security vuln scanners happy..
  app.disable('x-powered-by');
  app.use((_req, res, next) => {
    res.setHeader('x-content-type-options', 'nosniff');
    next();
  });

  // attach trace-id and request-id to request object and response
  app.use(traceMiddleware);

  // Aborted when the server starts shutting down, so long-polls can reply early
  app.locals.shutdownController = new AbortController();
  app.use((req, _res, next) => {
    req.shutdownSignal = app.locals.shutdownController.signal;
    next();
  });

  if (options.robotsTxt) {
    app.use('/robots.txt', (_req, res) => {
      res.header('Content-Type', 'text/plain');
      res.send('User-Agent: *\nDisallow: /\n');
    });
  }

  try {
    const taskclusterVersion = await loadVersion();
    app.use('/__version__', (_req, res) => {
      res.header('Content-Type', 'application/json');
      res.send(taskclusterVersion);
    });
  } catch {
    app.use('/__version__', (_req, res) => {
      res.header('Content-Type', 'application/json');
      res.status(500).send({ error: 'Not found' });
    });
  }

  // TODO: heartbeat endpoint should verify all dependent taskcluster services
  // captured in https://github.com/taskcluster/taskcluster/issues/4597
  app.use('/__heartbeat__', (_req, res) => {
    res.header('Content-Type', 'application/json');
    res.status(200).send({});
  });

  app.use('/__lbheartbeat__', (_req, res) => {
    res.header('Content-Type', 'application/json');
    res.status(200).send({});
  });

  options.apis.forEach(api => {
    api.express(app);
  });

  // Add some auxiliary methods to the app
  app.createServer = createServer;

  return app.createServer();
};
