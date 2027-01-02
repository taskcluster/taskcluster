import '../../prelude.js';
import builder from './api.js';
import exchanges from './exchanges.js';
import Handlers from './handlers/index.js';
import Intree from './intree.js';
import Ajv from 'ajv';
import addFormats from 'ajv-formats';
import taskcluster from '@taskcluster/client';
import config from '@taskcluster/lib-config';
import SchemaSet from '@taskcluster/lib-validate';
import loader from '@taskcluster/lib-loader';
import { MonitorManager } from '@taskcluster/lib-monitor';
import libReferences from '@taskcluster/lib-references';
import { App } from '@taskcluster/lib-app';
import tcdb from '@taskcluster/db';
import githubAuth from './github-auth.js';
import { Client, pulseCredentials } from '@taskcluster/lib-pulse';
import './monitor.js';
import { fileURLToPath } from 'node:url';

const load = loader(
  {
    cfg: {
      requires: ['profile'],
      setup: ({ profile }) =>
        config({
          profile,
          serviceName: 'github',
        }),
    },

    monitor: {
      requires: ['process', 'profile', 'cfg'],
      setup: ({ process, profile, cfg }) =>
        MonitorManager.setup({
          serviceName: 'github',
          processName: process,
          verify: profile !== 'production',
          ...cfg.monitoring,
        }),
    },

    schemaset: {
      requires: [],
      setup: () =>
        new SchemaSet({
          serviceName: 'github',
        }),
    },

    reference: {
      requires: [],
      setup: () => exchanges.reference(),
    },

    ajv: {
      requires: [],
      setup: () => {
        const ajv = new Ajv.default();
        addFormats(ajv);
        return ajv;
      },
    },

    generateReferences: {
      requires: ['schemaset'],
      setup: async ({ schemaset }) =>
        libReferences
          .fromService({
            schemaset,
            references: [
              builder.reference(),
              exchanges.reference(),
              MonitorManager.reference('github'),
              MonitorManager.metricsReference('github'),
            ],
          })
          .then(ref => ref.generateReferences()),
    },

    pulseClient: {
      requires: ['cfg', 'monitor'],
      setup: ({ cfg, monitor }) => {
        return new Client({
          namespace: 'taskcluster-github',
          monitor: monitor.childMonitor('pulse-client'),
          credentials: pulseCredentials(cfg.pulse),
        });
      },
    },

    publisher: {
      requires: ['cfg', 'schemaset', 'pulseClient'],
      setup: async ({ cfg, pulseClient, schemaset }) =>
        await exchanges.publisher({
          rootUrl: cfg.taskcluster.rootUrl,
          schemaset,
          client: pulseClient,
        }),
    },

    github: {
      requires: ['cfg', 'monitor'],
      setup: ({ cfg, monitor }) => githubAuth({ cfg, monitor: monitor.childMonitor('octokit') }),
    },

    intree: {
      requires: ['cfg', 'schemaset'],
      setup: ({ cfg, schemaset }) => Intree.setup({ cfg, schemaset }),
    },

    db: {
      requires: ['cfg', 'process', 'monitor'],
      setup: ({ cfg, process, monitor }) =>
        tcdb.setup({
          readDbUrl: cfg.postgres.readDbUrl,
          writeDbUrl: cfg.postgres.writeDbUrl,
          serviceName: 'github',
          monitor: monitor.childMonitor('db'),
          statementTimeout: process === 'server' ? 30000 : 0,
          connectionTimeoutMillis: process === 'server' ? 10000 : 0,
        }),
    },

    queueClient: {
      requires: ['cfg'],
      // This is a powerful Queue client without scopes to use throughout the handlers for things
      // where taskcluster-github is acting of its own accord
      // Where it is acting on behalf of a task, use this.queueClient.use({authorizedScopes: scopes}).blahblah
      // (see handlers.createTasks for example)
      setup: ({ cfg }) =>
        new taskcluster.Queue({
          rootUrl: cfg.taskcluster.rootUrl,
          credentials: cfg.taskcluster.credentials,
        }),
    },

    hooksClient: {
      requires: ['cfg'],
      // This is a powerful Hooks client without scopes to use throughout the handlers
      // Where it is acting on behalf of a repository, use this.hooksClient.use({authorizedScopes: scopes}).triggerHook
      setup: ({ cfg }) =>
        new taskcluster.Hooks({
          rootUrl: cfg.taskcluster.rootUrl,
          credentials: cfg.taskcluster.credentials,
        }),
    },

    authClient: {
      requires: ['cfg'],
      setup: ({ cfg }) =>
        new taskcluster.Auth({
          rootUrl: cfg.taskcluster.rootUrl,
          credentials: cfg.taskcluster.credentials,
        }),
    },

    api: {
      requires: ['cfg', 'monitor', 'schemaset', 'github', 'publisher', 'db', 'ajv', 'queueClient', 'intree'],
      setup: ({ cfg, monitor, schemaset, github, publisher, db, ajv, queueClient, intree }) => {
        const api = builder.build({
          rootUrl: cfg.taskcluster.rootUrl,
          context: {
            publisher,
            cfg,
            github,
            db,
            ajv,
            monitor: monitor.childMonitor('api-context'),
            queueClient,
            intree,
            schemaset,
          },
          monitor: monitor.childMonitor('api'),
          schemaset,
        });

        monitor.exposeMetrics('default');
        return api;
      },
    },

    server: {
      requires: ['cfg', 'api'],
      setup: ({ cfg, api }) =>
        App({
          port: cfg.server.port,
          env: cfg.server.env,
          forceSSL: cfg.server.forceSSL,
          trustProxy: cfg.server.trustProxy,
          keepAliveTimeoutSeconds: cfg.server.keepAliveTimeoutSeconds,
          apis: [api],
        }),
    },

    syncInstallations: {
      requires: ['github', 'db', 'monitor'],
      setup: ({ github, db, monitor }, ownName) => {
        return monitor.oneShot(ownName, async () => {
          const gh = await github.getAppGithub();
          // read the known integrations before asking GitHub, so that one created while
          // this is running is not mistaken for one that was removed
          const known = await db.fns.get_github_integrations(null, null);
          const active = new Map();
          for await (const { data } of gh.paginate.iterator(gh.apps.listInstallations, { per_page: 100 })) {
            for (const installation of data) {
              if (!installation.suspended_at) {
                active.set(installation.id, installation.account.login);
              }
            }
          }
          const removed = new Set(known.map(i => i.installation_id).filter(id => !active.has(id)));
          await Promise.all([...removed].map(id => db.fns.delete_github_integration(id)));
          const knownByOwner = new Map(known.map(i => [i.owner, i.installation_id]));
          const changed = [...active].filter(([id, login]) => knownByOwner.get(login) !== id);
          await Promise.all(changed.map(([id, login]) => db.fns.upsert_github_integration(login, id)));
        });
      },
    },

    expireBuilds: {
      requires: ['db', 'monitor'],
      setup: ({ db, monitor }, ownName) => {
        return monitor.oneShot(ownName, async () => {
          const started = Date.now();
          const now = new Date();
          const batchSize = 500;
          let deletedBuilds = 0;
          let refreshedBuilds = 0;
          let deletedChecks = 0;
          for (;;) {
            const [row] = await db.fns.expire_github_builds(now, batchSize);
            deletedBuilds += row.deleted_builds;
            refreshedBuilds += row.refreshed_builds;
            deletedChecks += row.deleted_checks;
            if (row.deleted_builds + row.refreshed_builds < batchSize) {
              break;
            }
          }
          monitor.info({
            message: 'expired github builds',
            deletedBuilds,
            refreshedBuilds,
            deletedChecks,
            durationMs: Date.now() - started,
          });
        });
      },
    },

    handlers: {
      requires: [
        'cfg',
        'github',
        'monitor',
        'intree',
        'schemaset',
        'reference',
        'pulseClient',
        'publisher',
        'db',
        'queueClient',
        'hooksClient',
        'authClient',
      ],
      setup: async ({
        cfg,
        github,
        monitor,
        intree,
        schemaset,
        reference,
        pulseClient,
        publisher,
        db,
        queueClient,
        hooksClient,
        authClient,
      }) =>
        new Handlers({
          rootUrl: cfg.taskcluster.rootUrl,
          credentials: cfg.pulse,
          monitor: monitor.childMonitor('handlers'),
          intree,
          reference,
          jobQueueName: cfg.app.jobQueue,
          deprecatedResultStatusQueueName: cfg.app.deprecatedResultStatusQueue,
          deprecatedInitialStatusQueueName: cfg.app.deprecatedInitialStatusQueue,
          resultStatusQueueName: cfg.app.resultStatusQueue,
          rerunQueueName: cfg.app.rerunQueue,
          taskclusterYmlQueueName: cfg.app.taskclusterYmlQueue,
          taskGroupExpiryQueueName: cfg.app.taskGroupExpiryQueue,
          context: { cfg, github, schemaset, db, publisher, hooksClient, authClient },
          pulseClient,
          queueClient,
        }),
    },

    worker: {
      requires: ['handlers'],
      setup: async ({ handlers }) => handlers.setup(),
    },
  },
  {
    profile: process.env.NODE_ENV,
    process: process.argv[2],
  }
);

// If this file is executed launch component from first argument
if (process.argv[1] === fileURLToPath(import.meta.url)) {
  load.crashOnError(process.argv[2]);
}

export default load;
