import assert from 'node:assert';
import { App } from '../src/index.js';
import request from 'superagent';
import express from 'express';
import { validate, version } from 'uuid';
import testing from '@taskcluster/lib-testing';
import fs from 'node:fs';
import path from 'node:path';

const __dirname = new URL('.', import.meta.url).pathname;
const REPO_ROOT = path.join(__dirname, '../../../');
const { version: VERSION } = JSON.parse(fs.readFileSync(path.resolve(REPO_ROOT, 'version.json'), 'utf8'));

const isUUIDv4 = id => validate(id) && version(id) === 4;

suite(testing.suiteName(), () => {
  // Test app creation
  suite('app({port: 0})', () => {
    let server;
    let port;

    const url = path => `http://localhost:${port}${path}`;

    suiteSetup(async () => {
      // this library expects an "api" to have an express method that sets it up..
      const fakeApi = {
        express(app) {
          const router = express.Router();
          router.get('/test', (_req, res) => {
            res.status(200).send('Okay this works');
          });
          router.get('/req-id', (req, res) => {
            res.status(200).send(
              JSON.stringify({
                valueSet: req.traceId,
              })
            );
          });
          app.use('/api/test/v1', router);
        },
      };

      // Create a simple app on an ephemeral port (kernel-assigned).
      server = await App({
        port: 0,
        env: 'development',
        forceSSL: false,
        forceHSTS: true,
        trustProxy: false,
        apis: [fakeApi],
      });
      port = server.address().port;
    });

    test('get /test', async () => {
      const res = await request.get(url('/api/test/v1/test'));
      assert(res.ok, 'Got response');
      assert.equal(res.text, 'Okay this works', 'Got the right text');
    });

    test('hsts header', async () => {
      const res = await request.get(url('/api/test/v1/test'));
      assert.equal(res.headers['strict-transport-security'], 'max-age=7776000000; includeSubDomains');
    });

    test('trace ids', async () => {
      const res = await request.get(url('/api/test/v1/req-id')).set('x-taskcluster-trace-id', 'foo/123').buffer();
      const body = JSON.parse(res.text);
      assert.equal(res.headers['x-for-trace-id'], 'foo/123');
      assert.equal(body.valueSet, 'foo/123');
    });

    test('trace ids (created when none passed in)', async () => {
      const res = await request.get(url('/api/test/v1/req-id')).buffer();
      const body = JSON.parse(res.text);
      assert(isUUIDv4(res.headers['x-for-trace-id']));
      assert(isUUIDv4(res.headers['x-for-request-id']));
      assert(isUUIDv4(body.valueSet));
    });

    test('/__version__', async () => {
      const res = await request.get(url('/__version__'));
      assert(res.ok, 'Got response');
      assert.equal(res.body.version, VERSION, 'Got the right version');
      assert.equal(res.headers['content-type'], 'application/json; charset=utf-8');
    });

    test('/__heartbeat__', async () => {
      const res = await request.get(url('/__heartbeat__'));
      assert(res.ok, 'Got response');
      assert.equal(res.status, 200);
      assert.equal(res.headers['content-type'], 'application/json; charset=utf-8');
    });

    test('/__lbheartbeat__', async () => {
      const res = await request.get(url('/__lbheartbeat__'));
      assert(res.ok, 'Got response');
      assert.equal(res.status, 200);
      assert.equal(res.headers['content-type'], 'application/json; charset=utf-8');
    });

    test('/not-found', async () => {
      try {
        await request.get(url('/api/test/v1/notfound'));
      } catch (err) {
        assert.equal(err.status, 404, 'Status code is 404');
        assert.equal(err.response.body.error, 'Not found', 'Response message is correct');
        assert.equal(
          err.response.headers['content-type'],
          'application/json; charset=utf-8',
          'Correct content-type is set to headers'
        );
        assert.equal(
          err.response.headers['content-security-policy'],
          "default-src 'none'; base-uri 'none'; frame-ancestors 'none'; report-uri /__cspreport__",
          'Correct CSP is set in headers'
        );
        return;
      }
      throw new Error('expected exception not seen');
    });

    test('graceful shutdown', async () => {
      const conn = request.get(url('/__heartbeat__')).set('Connection', 'keep-alive');

      // test sigterm signal stops accepting new connections
      await server.terminate();

      assert(conn.abort, 'connection aborted');
      try {
        await request.get(url('/__heartbeat__'));
      } catch (err) {
        assert.equal(err.code, 'ECONNREFUSED');
      }
    });

    suiteTeardown(() => server.terminate());
  });

  suite('graceful terminate', () => {
    let server;
    let port;
    const url = path => `http://localhost:${port}${path}`;

    setup(async () => {
      const fakeApi = {
        express(app) {
          const router = express.Router();
          router.get('/slow', (_req, res) => {
            setTimeout(() => res.status(200).send('slow done'), 300);
          });
          router.get('/long-poll', (req, res) => {
            req.shutdownSignal.addEventListener('abort', () => res.status(200).send('shutting down'));
          });
          app.use('/api/test/v1', router);
        },
      };
      server = await App({
        port: 0,
        env: 'development',
        forceSSL: false,
        trustProxy: false,
        apis: [fakeApi],
      });
      port = server.address().port;
    });

    teardown(() => server.terminate());

    test('in-flight requests complete and long-polls are released', async () => {
      // superagent only sends once `.then` is called
      const slow = request.get(url('/api/test/v1/slow')).then(res => res);
      const longPoll = request.get(url('/api/test/v1/long-poll')).then(res => res);
      await testing.sleep(100); // let both requests reach the server

      await server.terminate({ gracefulTimeoutMs: 10000 });

      assert.equal((await slow).text, 'slow done');
      assert.equal((await longPoll).text, 'shutting down');
    });

    test('connections still open after the timeout are closed', async () => {
      const hung = request.get(url('/api/test/v1/slow')).then(res => res);
      await testing.sleep(100);

      await server.terminate({ gracefulTimeoutMs: 50 });

      await assert.rejects(hung, err => err.code === 'ECONNRESET' || err.message === 'socket hang up');
    });
  });
});
