import assert from 'node:assert';
import helper from './helper.js';
import testing from '@taskcluster/lib-testing';
import taskcluster from '@taskcluster/client';
import slugid from 'slugid';
import { LEVELS } from '@taskcluster/lib-monitor';
import sinon from 'sinon';
import { WorkerPool, Worker } from '../src/data.js';
import { TestingProvider } from '../src/providers/testing.js';

helper.secrets.mockSuite(testing.suiteName(), [], (mock, skipping) => {
  helper.withDb(mock, skipping);
  helper.withPulse(skipping);
  helper.withFakeNotify(skipping);
  helper.withFakeQueue(skipping);
  helper.withProviders();
  helper.withServer(skipping);
  helper.withProvisioner(skipping);
  helper.resetTables();

  let monitor;
  suiteSetup(async () => {
    monitor = await helper.load('monitor');
  });
  const makeDurationPredictable = msg => {
    if (msg?.Fields?.duration) {
      msg.Fields.duration = 1;
    }
    return msg;
  };

  suite('provisioning loop', () => {
    const testCase = async ({ workers = [], workerPools = [], assertion, expectErrors = false }) => {
      await Promise.all(
        workers.map(async w => {
          const worker = Worker.fromApi(w);
          await worker.create(helper.db);
          if (w.quarantineUntil) {
            await helper.withAdminDbClient(async client => {
              await client.query(
                `insert
              into queue_workers
              (task_queue_id, worker_group, worker_id, recent_tasks, quarantine_until, expires, first_claim, last_date_active) values
              ($1, $2, $3, jsonb_build_array(), $4, now() + interval '1 hour', now() - interval '1 hour', now())`,
                [w.workerPoolId, w.workerGroup, w.workerId, w.quarantineUntil]
              );
            });
          }
        })
      );
      await Promise.all(
        workerPools.map(async wp => {
          if (wp.input) {
            await helper.workerManager.createWorkerPool(wp.workerPoolId, wp.input);
          } else {
            const workerPool = WorkerPool.fromApi(wp);
            await workerPool.create(helper.db);
          }
        })
      );
      await helper.initiateProvisioner();
      await testing.poll(async () => {
        if (!expectErrors) {
          const error = monitor.manager.messages.find(({ Type }) => Type === 'monitor.error');
          if (error) {
            throw new Error(JSON.stringify(error, null, 2));
          }
        }
        await Promise.all(
          workerPools.map(async wp => {
            const pId = wp.providerId || wp.input.providerId;
            assert.deepEqual(
              makeDurationPredictable(
                monitor.manager.messages.find(
                  msg => msg.Type === 'worker-pool-provisioned' && msg.Fields.workerPoolId === wp.workerPoolId
                )
              ),
              {
                Logger: 'taskcluster.test.provisioner',
                Type: 'worker-pool-provisioned',
                Fields: { workerPoolId: wp.workerPoolId, providerId: pId, v: 2, duration: 1 },
                Severity: LEVELS.info,
              }
            );
            const msg = monitor.manager.messages.find(
              msg => msg.Type === 'test-provision' && msg.Fields.workerPoolId === wp.workerPoolId
            );
            assert.deepEqual(msg, {
              Logger: `taskcluster.test.provider.${pId}`,
              Type: 'test-provision',
              Fields: {
                workerPoolId: wp.workerPoolId,
                workerInfo: {
                  existingCapacity: wp.existingCapacity,
                  requestedCapacity: msg.Fields.workerInfo.requestedCapacity,
                  stoppingCapacity: wp.stoppingCapacity || 0,
                },
              },
              Severity: LEVELS.notice,
            });
          })
        );
        if (assertion) {
          await assertion();
        }
      });
      await helper.terminateProvisioner();
      if (expectErrors) {
        monitor.manager.reset();
      }
    };

    test('single worker pool', () =>
      testCase({
        workerPools: [
          {
            workerPoolId: 'pp/ee',
            existingCapacity: 0,
            input: {
              providerId: 'testing1',
              description: 'bar',
              config: {},
              owner: 'example@example.com',
              emailOnError: false,
            },
          },
        ],
      }));

    test('single worker pool (with running worker)', () =>
      testCase({
        workers: [
          {
            workerPoolId: 'ff/ee',
            workerGroup: 'whatever',
            workerId: 'testing-OLD',
            providerId: 'testing1',
            created: new Date(),
            lastModified: new Date(),
            lastChecked: new Date(),
            expires: taskcluster.fromNow('1 hour'),
            capacity: 1,
            state: Worker.states.RUNNING,
            providerData: {},
          },
        ],
        workerPools: [
          {
            workerPoolId: 'ff/ee',
            existingCapacity: 1,
            input: {
              providerId: 'testing1',
              description: 'bar',
              config: {},
              owner: 'example@example.com',
              emailOnError: false,
            },
          },
        ],
      }));

    test('single worker pool (with quarantined worker)', () =>
      testCase({
        workers: [
          {
            workerPoolId: 'ff/ee',
            workerGroup: 'whatever',
            workerId: 'testing-OLD',
            providerId: 'testing1',
            created: new Date(),
            lastModified: new Date(),
            lastChecked: new Date(),
            expires: taskcluster.fromNow('1 hour'),
            capacity: 1,
            state: Worker.states.RUNNING,
            providerData: {},
            quarantineUntil: taskcluster.fromNow('1 hour'),
          },
        ],
        workerPools: [
          {
            workerPoolId: 'ff/ee',
            existingCapacity: 0, // quarantined worker is not considered "existing"
            input: {
              providerId: 'testing1',
              description: 'bar',
              config: {},
              owner: 'example@example.com',
              emailOnError: false,
            },
          },
        ],
      }));

    test('single worker pool (with stopping worker)', () =>
      testCase({
        workers: [
          {
            workerPoolId: 'ff/ee',
            workerGroup: 'whatever',
            workerId: 'test-stopping',
            providerId: 'testing1',
            created: new Date(),
            lastModified: new Date(),
            lastChecked: new Date(),
            expires: taskcluster.fromNow('1 hour'),
            capacity: 1,
            state: Worker.states.STOPPING,
            providerData: {},
            quarantineUntil: taskcluster.fromNow('1 hour'),
          },
        ],
        workerPools: [
          {
            workerPoolId: 'ff/ee',
            existingCapacity: 0,
            stoppingCapacity: 1,
            input: {
              providerId: 'testing1',
              description: 'bar',
              config: {},
              owner: 'example@example.com',
              emailOnError: false,
            },
          },
        ],
      }));

    test('multiple worker pools, same provider', () =>
      testCase({
        workerPools: [
          {
            workerPoolId: 'pp/ee',
            existingCapacity: 0,
            input: {
              providerId: 'testing1',
              description: 'bar',
              config: {},
              owner: 'example@example.com',
              emailOnError: false,
            },
          },
          {
            workerPoolId: 'pp/ee2',
            existingCapacity: 0,
            input: {
              providerId: 'testing1',
              description: 'bar',
              config: {},
              owner: 'example@example.com',
              emailOnError: false,
            },
          },
        ],
      }));

    test('multiple worker pools, different provider', () =>
      testCase({
        workerPools: [
          {
            workerPoolId: 'pp/ee',
            existingCapacity: 0,
            input: {
              providerId: 'testing1',
              description: 'bar',
              config: {},
              owner: 'example@example.com',
              emailOnError: false,
            },
          },
          {
            workerPoolId: 'pp/ee2',
            existingCapacity: 0,
            input: {
              providerId: 'testing2',
              description: 'bar',
              config: {},
              owner: 'example@example.com',
              emailOnError: false,
            },
          },
        ],
      }));

    test('worker for previous provider is stopped', () =>
      testCase({
        workers: [
          {
            workerPoolId: 'ff/ee',
            existingCapacity: 0,
            workerGroup: 'whatever',
            workerId: 'testing-OLD',
            providerId: 'testing1',
            created: new Date(),
            lastModified: new Date(),
            lastChecked: new Date(),
            expires: taskcluster.fromNow('1 hour'),
            capacity: 1,
            state: Worker.states.STOPPED,
            providerData: {},
          },
          {
            workerPoolId: 'ff/ee',
            existingCapacity: 0,
            workerGroup: 'whatever',
            workerId: 'testing-123',
            providerId: 'testing2',
            created: new Date(),
            lastModified: new Date(),
            lastChecked: new Date(),
            expires: taskcluster.fromNow('1 hour'),
            capacity: 1,
            state: Worker.states.REQUESTED,
            providerData: {},
          },
        ],
        workerPools: [
          {
            workerPoolId: 'ff/ee',
            existingCapacity: 1,
            providerId: 'testing2',
            previousProviderIds: ['testing1'],
            description: '',
            created: taskcluster.fromNow('-1 hour'),
            lastModified: taskcluster.fromNow('-1 hour'),
            config: {},
            owner: 'foo@example.com',
            emailOnError: false,
            providerData: {},
          },
        ],
        expectErrors: true,
        assertion: async () => {
          const wp = await WorkerPool.get(helper.db, 'ff/ee');
          assert.deepEqual(wp.previousProviderIds, []);
        },
      }));
  });

  suite('provision', () => {
    test('provision scan provisions a worker pool', async () => {
      await WorkerPool.fromApi({
        workerPoolId: 'pp/ww',
        providerId: 'testing1',
        previousProviderIds: [],
        description: '',
        created: new Date(),
        lastModified: new Date(),
        config: {},
        owner: 'me@example.com',
        emailOnError: false,
        providerData: {},
      }).create(helper.db);
      const provisioner = await helper.load('provisioner');
      await provisioner.provision();
      assert.deepEqual(
        makeDurationPredictable(
          monitor.manager.messages.find(
            msg => msg.Type === 'worker-pool-provisioned' && msg.Fields.workerPoolId === 'pp/ww'
          )
        ),
        {
          Logger: 'taskcluster.test.provisioner',
          Type: 'worker-pool-provisioned',
          Fields: { workerPoolId: 'pp/ww', providerId: 'testing1', v: 2, duration: 1 },
          Severity: LEVELS.info,
        }
      );
    });

    test('provision scan skips worker pools with unknown providerId', async () => {
      await WorkerPool.fromApi({
        workerPoolId: 'pp/ww',
        providerId: 'NO-SUCH',
        previousProviderIds: [],
        description: '',
        created: new Date(),
        lastModified: new Date(),
        config: {},
        owner: 'me@example.com',
        emailOnError: false,
        providerData: {},
      }).create(helper.db);
      const provisioner = await helper.load('provisioner');
      await provisioner.provision();
      assert.deepEqual(
        monitor.manager.messages.find(
          msg => msg.Type === 'worker-pool-provisioned' && msg.Fields.workerPoolId === 'pp/ww'
        ),
        undefined
      );
      assert.deepEqual(
        monitor.manager.messages.find(msg => msg.Type === 'monitor.generic'),
        {
          Logger: 'taskcluster.test.provisioner',
          Type: 'monitor.generic',
          Fields: { message: 'Worker pool pp/ww has unknown providerId NO-SUCH' },
          Severity: LEVELS.warning,
        }
      );
    });

    test('provision scan skips worker pools with unknown previous providerId', async () => {
      await WorkerPool.fromApi({
        workerPoolId: 'pp/ww',
        providerId: 'testing1',
        previousProviderIds: ['NO-SUCH'],
        description: '',
        created: new Date(),
        lastModified: new Date(),
        config: {},
        owner: 'me@example.com',
        emailOnError: false,
        providerData: {},
      }).create(helper.db);
      const provisioner = await helper.load('provisioner');
      await provisioner.provision();
      assert.deepEqual(
        makeDurationPredictable(
          monitor.manager.messages.find(
            msg => msg.Type === 'worker-pool-provisioned' && msg.Fields.workerPoolId === 'pp/ww'
          )
        ),
        {
          Logger: 'taskcluster.test.provisioner',
          Type: 'worker-pool-provisioned',
          Fields: { workerPoolId: 'pp/ww', providerId: 'testing1', v: 2, duration: 1 },
          Severity: LEVELS.info,
        }
      );
      assert.deepEqual(
        monitor.manager.messages.find(msg => msg.Type === 'monitor.generic'),
        {
          Logger: 'taskcluster.test.provisioner',
          Type: 'monitor.generic',
          Fields: { message: 'Worker pool pp/ww has unknown previousProviderIds entry NO-SUCH (ignoring)' },
          Severity: LEVELS.info,
        }
      );
    });

    test('terminate finishes the pool in progress and skips the rest', async () => {
      for (const workerPoolId of ['pp/aa', 'pp/bb']) {
        await WorkerPool.fromApi({
          workerPoolId,
          providerId: 'testing1',
          previousProviderIds: [],
          description: '',
          created: new Date(),
          lastModified: new Date(),
          config: {},
          owner: 'me@example.com',
          emailOnError: false,
          providerData: {},
        }).create(helper.db);
      }

      // earlier tests leave a cached provisioner behind (possibly mid-loop)
      helper.load.remove('provisioner');
      const provider = (await helper.load('provisioner')).providers.get('testing1');
      const originalProvision = provider.provision;
      let started, release;
      const startedPromise = new Promise(resolve => (started = resolve));
      const releasePromise = new Promise(resolve => (release = resolve));
      const provisioned = [];
      provider.provision = async ({ workerPool }) => {
        started();
        await releasePromise;
        provisioned.push(workerPool.workerPoolId);
      };

      try {
        await helper.initiateProvisioner();
        await startedPromise;

        let terminated = false;
        const terminating = helper.terminateProvisioner().then(() => (terminated = true));
        await new Promise(resolve => setTimeout(resolve, 50));
        assert(!terminated, 'terminate must wait for the pool in progress');

        release();
        await terminating;
        assert.deepEqual(provisioned, ['pp/aa']);
      } finally {
        provider.provision = originalProvision;
      }
    });

    suite('watchdog and repeated failures', () => {
      let provisioner, provider, originalProvision, release, startedPromise, provisioned;

      setup(async () => {
        await WorkerPool.fromApi({
          workerPoolId: 'pp/aa',
          providerId: 'testing1',
          previousProviderIds: [],
          description: '',
          created: new Date(),
          lastModified: new Date(),
          config: {},
          owner: 'me@example.com',
          emailOnError: false,
          providerData: {},
        }).create(helper.db);

        helper.load.remove('provisioner');
        provisioner = await helper.load('provisioner');
        provider = provisioner.providers.get('testing1');
        originalProvision = provider.provision;
        let started;
        startedPromise = new Promise(resolve => (started = resolve));
        const releasePromise = new Promise(resolve => (release = resolve));
        provisioned = [];
        provider.provision = async ({ workerPool }) => {
          started();
          await releasePromise;
          provisioned.push(workerPool.workerPoolId);
        };
      });

      teardown(() => {
        release();
        provider.provision = originalProvision;
        sinon.restore();
        helper.load.remove('provisioner');
      });

      test('the loop touches the watchdog after each pool', async () => {
        release();
        let touches = 0;
        await provisioner.provision({ touch: () => touches++ });
        assert.deepEqual(provisioned, ['pp/aa']);
        assert.equal(touches, 1);
      });

      test('repeated failures exit only after the pool in progress, bounded by exitTimeout', async () => {
        let exited;
        const exitPromise = new Promise(resolve => (exited = resolve));
        sinon.stub(process, 'exit').callsFake(code => exited(code));
        provisioner.exitTimeout = 50;

        await provisioner.iterate.start();
        await startedPromise;
        provisioner.iterate.emit('error', new Error('boom'));

        // the pool never finishes, so exit happens once exitTimeout expires
        assert.equal(await exitPromise, 1);
        assert(provisioner.stopping);
        release();
        await provisioner.iterate.stop();
        monitor.manager.reset();
      });
    });

    const healthWindowCases = [
      { name: 'the default window', healthWindowMinutes: undefined, workerPoolId: 'pp/hh', expected: 1 },
      { name: 'a configured window', healthWindowMinutes: 60, workerPoolId: 'pp/hh60', expected: 2 },
    ];
    for (const { name, healthWindowMinutes, workerPoolId, expected } of healthWindowCases) {
      test(`provision scan collects launch config health within ${name}`, async () => {
        await WorkerPool.fromApi({
          workerPoolId,
          providerId: 'testing1',
          previousProviderIds: [],
          description: '',
          created: new Date(),
          lastModified: new Date(),
          config: {},
          owner: 'me@example.com',
          emailOnError: false,
          providerData: {},
        }).create(helper.db);

        const minutesAgo = minutes => new Date(Date.now() - minutes * 60 * 1000);
        const addError = reported =>
          helper.db.fns.create_worker_pool_error_launch_config(
            slugid.v4(),
            workerPoolId,
            reported,
            'operation-error',
            'Operation Error',
            'zone does not have enough resources',
            {},
            'lc1'
          );
        await addError(minutesAgo(5)); // inside both windows
        await addError(minutesAgo(30)); // inside only the 60 minute window

        const addWorker = (workerId, lastModified, state) =>
          Worker.fromApi({
            workerPoolId,
            workerGroup: 'wg',
            workerId,
            providerId: 'testing1',
            lastModified,
            capacity: 1,
            state,
            launchConfigId: 'lc1',
            providerData: {},
          }).create(helper.db);
        await addWorker('recent-running', minutesAgo(5), Worker.states.RUNNING); // inside both windows
        await addWorker('old-running', minutesAgo(30), Worker.states.RUNNING); // inside only the 60 minute window

        let captured;
        const originalProvision = TestingProvider.prototype.provision;
        TestingProvider.prototype.provision = async ({ workerPool, workerPoolStats }) => {
          if (workerPool.workerPoolId === workerPoolId) {
            captured = workerPoolStats;
          }
        };
        try {
          const provisioner = await helper.load('provisioner');
          const originalWindow = provisioner.healthWindowMinutes;
          if (healthWindowMinutes) {
            provisioner.healthWindowMinutes = healthWindowMinutes;
          }
          try {
            await provisioner.provision();
          } finally {
            provisioner.healthWindowMinutes = originalWindow;
          }
        } finally {
          TestingProvider.prototype.provision = originalProvision;
        }

        assert.ok(captured, 'provider.provision should have been called for the pool');
        assert.equal(captured.errorsByLaunchConfig.get('lc1'), expected);
        assert.equal(captured.successesByLaunchConfig.get('lc1'), expected);
      });
    }
  });

  suite('deprovisioning loop', () => {
    test('create and destroy', async () => {
      const workerPool = {
        workerPoolId: 'pp/ee',
        input: {
          providerId: 'testing1',
          description: 'bar',
          config: {},
          owner: 'example@example.com',
          emailOnError: false,
        },
      };
      await helper.workerManager.createWorkerPool(workerPool.workerPoolId, workerPool.input);
      const provisioner = await helper.load('provisioner');
      await provisioner.provision();
      assert.deepEqual(
        monitor.manager.messages.find(
          msg => msg.Type === 'test-provision' && msg.Fields.workerPoolId === workerPool.workerPoolId
        ),
        {
          Logger: `taskcluster.test.provider.${workerPool.input.providerId}`,
          Type: 'test-provision',
          Fields: {
            workerPoolId: workerPool.workerPoolId,
            workerInfo: {
              existingCapacity: 0,
              requestedCapacity: 0,
              stoppingCapacity: 0,
            },
          },
          Severity: LEVELS.notice,
        }
      );

      await monitor.manager.reset(); // So we can assert there is no provisioning message this time
      workerPool.input.providerId = 'null-provider';
      await helper.workerManager.updateWorkerPool(workerPool.workerPoolId, workerPool.input);
      await provisioner.provision();

      assert(!monitor.manager.messages.find(msg => msg.Type === 'test-provision'));
      assert.deepEqual(
        monitor.manager.messages.find(
          msg => msg.Type === 'test-deprovision' && msg.Fields.workerPoolId === workerPool.workerPoolId
        ),
        {
          Logger: 'taskcluster.test.provider.testing1', // This is the old providerId
          Type: 'test-deprovision',
          Fields: { workerPoolId: workerPool.workerPoolId },
          Severity: LEVELS.notice,
        }
      );
    });

    test('create and change', async () => {
      const workerPool = {
        workerPoolId: 'pp/ee',
        input: {
          providerId: 'testing1',
          description: 'bar',
          config: {},
          owner: 'example@example.com',
          emailOnError: false,
        },
      };
      await helper.workerManager.createWorkerPool(workerPool.workerPoolId, workerPool.input);
      const provisioner = await helper.load('provisioner');
      await provisioner.provision();
      assert.deepEqual(
        monitor.manager.messages.find(
          msg => msg.Type === 'test-provision' && msg.Fields.workerPoolId === workerPool.workerPoolId
        ),
        {
          Logger: `taskcluster.test.provider.${workerPool.input.providerId}`,
          Type: 'test-provision',
          Fields: {
            workerPoolId: workerPool.workerPoolId,
            workerInfo: {
              existingCapacity: 0,
              requestedCapacity: 0,
              stoppingCapacity: 0,
            },
          },
          Severity: LEVELS.notice,
        }
      );

      await monitor.manager.reset(); // So we can assert there is no provisioning message this time
      workerPool.input.providerId = 'testing2';
      await helper.workerManager.updateWorkerPool(workerPool.workerPoolId, workerPool.input);
      await provisioner.provision();

      assert(!monitor.manager.messages.find(msg => msg.Type === 'test-provision' && msg.Logger.endsWith('testing1')));
      assert.deepEqual(
        monitor.manager.messages.find(
          msg => msg.Type === 'test-deprovision' && msg.Fields.workerPoolId === workerPool.workerPoolId
        ),
        {
          Logger: 'taskcluster.test.provider.testing1', // This is the old providerId
          Type: 'test-deprovision',
          Fields: { workerPoolId: workerPool.workerPoolId },
          Severity: LEVELS.notice,
        }
      );
      assert.deepEqual(
        monitor.manager.messages.find(
          msg => msg.Type === 'test-provision' && msg.Fields.workerPoolId === workerPool.workerPoolId
        ),
        {
          Logger: `taskcluster.test.provider.${workerPool.input.providerId}`,
          Type: 'test-provision',
          Fields: {
            workerPoolId: workerPool.workerPoolId,
            workerInfo: {
              existingCapacity: 0,
              requestedCapacity: 0,
              stoppingCapacity: 0,
            },
          },
          Severity: LEVELS.notice,
        }
      );
    });
  });
});
