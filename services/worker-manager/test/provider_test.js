import assert from 'node:assert';
import helper from './helper.js';
import { Provider } from '../src/providers/provider.js';
import taskcluster from '@taskcluster/client';
import testing from '@taskcluster/lib-testing';
import { WorkerPool, WorkerPoolError, Worker } from '../src/data.js';
import { LEVELS } from '@taskcluster/lib-monitor';
import sinon from 'sinon';
import { WeightedRandomConfig } from '../src/launch-config-selector.js';

helper.secrets.mockSuite(testing.suiteName(), [], (mock, skipping) => {
  helper.withDb(mock, skipping);
  helper.withPulse(skipping);
  helper.withFakeNotify(skipping);
  helper.resetTables();

  let monitor;
  suiteSetup(async () => {
    monitor = await helper.load('monitor');
  });

  let oldnow;
  setup(() => {
    oldnow = Date.now;
    Date.now = () => 100;
  });

  teardown(() => {
    Date.now = oldnow;
  });

  const createWP = async (overrides = {}) => {
    const workerPool = WorkerPool.fromApi({
      workerPoolId: 'ww/tt',
      providerId: 'testing1',
      description: 'none',
      scheduledForDeletion: false,
      config: {},
      owner: 'whatever@example.com',
      emailOnError: false,
      ...overrides,
    });
    await workerPool.create(helper.db);
    return workerPool;
  };

  const createProvider = async () =>
    new Provider({
      providerId: 'testing1',
      notify: await helper.load('notify'),
      db: helper.db,
      monitor,
      WorkerPoolError: WorkerPoolError,
      estimator: await helper.load('estimator'),
      validator: await helper.load('validator'),
      publisher: await helper.load('publisher'),
      launchConfigSelector: await helper.load('launchConfigSelector'),
    });

  suite('interpretLifecycle', () => {
    test('no lifecycle', async () => {
      assert.equal(345600100, Provider.interpretLifecycle({}).terminateAfter);
    });

    test('empty lifecycle', async () => {
      assert.equal(345600100, Provider.interpretLifecycle({ lifecycle: {} }).terminateAfter);
    });

    test('no queueInactivityTimeout', async () => {
      assert.equal(7200000, Provider.interpretLifecycle({}).queueInactivityTimeout);
    });

    test('only queueInactivityTimeout', async () => {
      assert.equal(
        4000,
        Provider.interpretLifecycle({
          lifecycle: { queueInactivityTimeout: 4 },
        }).queueInactivityTimeout
      );
    });

    test('only registrationTimeout', async () => {
      assert.deepEqual(
        {
          terminateAfter: 10100,
          reregistrationTimeout: 345600000,
          queueInactivityTimeout: 7200000,
        },
        Provider.interpretLifecycle({ lifecycle: { registrationTimeout: 10 } })
      );
    });

    test('only reregistrationTimeout', async () => {
      assert.deepEqual(
        {
          terminateAfter: 10100,
          reregistrationTimeout: 10000,
          queueInactivityTimeout: 7200000,
        },
        Provider.interpretLifecycle({ lifecycle: { reregistrationTimeout: 10 } })
      );
    });

    test('greater registrationTimeout', async () => {
      assert.deepEqual(
        {
          terminateAfter: 10100,
          reregistrationTimeout: 10000,
          queueInactivityTimeout: 5000,
        },
        Provider.interpretLifecycle({
          lifecycle: {
            registrationTimeout: 100,
            reregistrationTimeout: 10,
            queueInactivityTimeout: 5,
          },
        })
      );
    });

    test('greater reregistrationTimeout', async () => {
      assert.deepEqual(
        {
          terminateAfter: 10100,
          reregistrationTimeout: 100000,
          queueInactivityTimeout: 7200000,
        },
        Provider.interpretLifecycle({
          lifecycle: {
            registrationTimeout: 10,
            reregistrationTimeout: 100,
          },
        })
      );
    });
  });

  suite('isZombie', () => {
    test('default queue inactivity timeout', () => {
      Date.now = oldnow;
      const worker = Worker.fromApi({});
      worker.created = taskcluster.fromNow('-4 hours');
      worker.firstClaim = null;
      worker.lastDateActive = null;
      const res = Provider.isZombie({ worker });
      assert.equal(res.isZombie, true);
      assert.match(res.reason, /queueInactivityTimeout=7200s/);
    });
    test('no firstClaim', () => {
      Date.now = oldnow;
      const worker = Worker.fromApi({});
      worker.created = taskcluster.fromNow('-4 hours');
      worker.firstClaim = null;
      worker.lastDateActive = null;
      const res = Provider.isZombie({ worker });
      assert.equal(res.isZombie, true);
      assert.match(res.reason, /worker never claimed work/);
    });
    test('not active within queueInactivityTimeout', () => {
      Date.now = oldnow;
      const worker = Worker.fromApi({
        providerData: {
          queueInactivityTimeout: 1,
        },
      });
      worker.created = taskcluster.fromNow('-5 minutes');
      worker.firstClaim = taskcluster.fromNow('-4 minutes');
      worker.lastDateActive = taskcluster.fromNow('-3 minutes');
      const res = Provider.isZombie({ worker });
      assert.equal(res.isZombie, true);
      assert.match(res.reason, /worker inactive/);
    });
    test('not a zombie', () => {
      Date.now = oldnow;
      const worker = Worker.fromApi({
        providerData: {
          queueInactivityTimeout: 60 * 60 * 24 * 1000,
        },
      });
      worker.created = taskcluster.fromNow('-5 minutes');
      worker.firstClaim = taskcluster.fromNow('-4 minutes');
      worker.lastDateActive = taskcluster.fromNow('-3 minutes');
      const res = Provider.isZombie({ worker });
      assert.equal(res.isZombie, false);
    });
    test('fields not fetched from database (defensive check)', () => {
      Date.now = oldnow;
      const worker = Worker.fromApi({});
      worker.created = taskcluster.fromNow('-4 hours');
      // Intentionally leave firstClaim and lastDateActive as undefined
      const res = Provider.isZombie({ worker });
      assert.equal(res.isZombie, false);
      assert.match(res.reason, /queue fields not fetched/);
    });
  });

  suite('reportError', () => {
    let provider;
    suiteSetup(async () => {
      provider = await createProvider();
    });

    test('report errors (no email)', async () => {
      const workerPool = await createWP();

      await provider.reportError({
        workerPool,
        kind: 'something-error',
        title: 'And Error about Something',
        description: 'WHO KNOWS',
        notify: helper.notify,
        WorkerPoolError: WorkerPoolError,
      });

      const errors = await helper.db.fns.get_worker_pool_errors_for_worker_pool2(null, 'ww/tt', null, null, null);
      assert.equal(errors.length, 1);
      assert.equal(errors[0].worker_pool_id, 'ww/tt');

      assert.equal(helper.notify.emails.length, 0);
    });

    test('report errors truncates oversized title and description', async () => {
      const workerPool = await createWP();

      await provider.reportError({
        workerPool,
        kind: 'something-error',
        title: 'T'.repeat(500),
        description: 'The sizes available are: '.concat('Standard_NV12s_v3, '.repeat(1400)),
        notify: helper.notify,
        WorkerPoolError: WorkerPoolError,
      });

      const [error] = await helper.db.fns.get_worker_pool_errors_for_worker_pool2(null, 'ww/tt', null, null, null);
      assert(error.description.length <= 10240);
      assert.match(error.description, /^The sizes available are: .*…\[truncated \d+ chars\]$/);
      assert(error.title.length <= 128);
      assert.match(error.title, /…\[truncated \d+ chars\]$/);
    });

    test('report errors dedups emails on the full, untruncated description', async () => {
      const workerPool = await createWP({ emailOnError: true });
      const base = {
        workerPool,
        kind: 'big-error',
        title: 'Big',
        notify: helper.notify,
        WorkerPoolError: WorkerPoolError,
      };
      await provider.reportError({ ...base, description: `${'a'.repeat(30000)}X` });
      await provider.reportError({ ...base, description: `${'a'.repeat(30000)}Y` });
      assert.equal(helper.notify.emails.length, 2);
    });

    test('report errors (w/ email)', async () => {
      const workerPool = await createWP({ emailOnError: true });

      await provider.reportError({
        workerPool,
        kind: 'something-error',
        title: 'And Error about Something',
        description: 'WHO KNOWS',
        notify: helper.notify,
        WorkerPoolError: WorkerPoolError,
      });

      const errors = await helper.db.fns.get_worker_pool_errors_for_worker_pool2(null, 'ww/tt', null, null, null);
      assert.equal(errors.length, 1);
      assert.equal(errors[0].worker_pool_id, 'ww/tt');

      assert.equal(helper.notify.emails.length, 1);
      assert.equal(helper.notify.emails[0].address, 'whatever@example.com');
    });

    test('report errors (no duplicate emails)', async () => {
      const workerPool = await createWP({ emailOnError: true });
      const errorDetails = {
        workerPool,
        kind: 'duplicate-email-error',
        title: 'I want only one copy of this please',
        description: 'availability bla-bla',
        notify: helper.notify,
        WorkerPoolError: WorkerPoolError,
      };
      await provider.reportError(errorDetails);

      const errors = await helper.db.fns.get_worker_pool_errors_for_worker_pool2(null, 'ww/tt', null, null, null);
      assert.equal(errors.length, 1);
      assert.equal(errors[0].worker_pool_id, 'ww/tt');

      assert.equal(helper.notify.emails.length, 1);
      assert.equal(helper.notify.emails[0].address, 'whatever@example.com');

      await provider.reportError(errorDetails);
      await provider.reportError(errorDetails);

      const errors2 = await helper.db.fns.get_worker_pool_errors_for_worker_pool2(null, 'ww/tt', null, null, null);
      assert.equal(errors2.length, 3);
      assert.equal(helper.notify.emails.length, 1);
    });

    test('worker-pool-error falls back to extra.code when extra.errorCode is absent', async () => {
      const workerPool = await createWP();

      await provider.reportError({
        workerPool,
        kind: 'something-error',
        title: 'And Error about Something',
        description: 'WHO KNOWS',
        notify: helper.notify,
        WorkerPoolError: WorkerPoolError,
        extra: {
          code: 'SOME_AZURE_CODE',
        },
      });

      helper.assertPulseMessage('worker-pool-error', m => m.payload.errorCode === 'SOME_AZURE_CODE');
    });

    test('report errors (w/ email and extraInfo)', async () => {
      const workerPool = await createWP({ emailOnError: true });

      await provider.reportError({
        workerPool,
        kind: 'something-error',
        title: 'And Error about Something',
        description: 'WHO KNOWS',
        notify: helper.notify,
        WorkerPoolError: WorkerPoolError,
        extra: {
          foo: 'bar-123-456',
        },
      });

      const errors = await helper.db.fns.get_worker_pool_errors_for_worker_pool2(null, 'ww/tt', null, null, null);
      assert.equal(errors.length, 1);
      assert.equal(errors[0].worker_pool_id, 'ww/tt');

      assert.equal(helper.notify.emails.length, 1);
      assert.equal(helper.notify.emails[0].address, 'whatever@example.com');
      assert(helper.notify.emails[0].content.includes('bar-123-456'));

      const msg = monitor.manager.messages.find(msg => msg.Type === 'worker-error');
      if (msg) {
        msg.Fields.errorId = 'errorId'; // since it's random otherwise
        msg.Fields.reported = 'now'; // since it's random otherwise
      }
      assert.deepEqual(msg, {
        Logger: 'taskcluster.test',
        Type: 'worker-error',
        Fields: {
          workerPoolId: 'ww/tt',
          errorId: 'errorId',
          reported: 'now',
          kind: 'something-error',
          title: 'And Error about Something',
          description: 'WHO KNOWS',
          v: 1,
        },
        Severity: LEVELS.notice,
      });
    });

    test('calc seen total', () => {
      assert.equal(0, Provider.calcSeenTotal());
      assert.equal(
        1,
        Provider.calcSeenTotal({
          'gecko-t/cpu': 1,
        })
      );
      assert.equal(
        55,
        Provider.calcSeenTotal({
          'gecko-t/win95-sp2': 33,
          'gecko-t/win98-x64': 20,
          'gecko-t/win7-gpu': 1,
          'gecko-t/win7-x64': 1,
        })
      );
    });
  });

  suite('selectLaunchConfigsForSpawn', () => {
    let provider;

    suiteSetup(async () => {
      provider = await createProvider();
    });

    test('selects configs', async () => {
      const workerPool = await createWP();

      const configs = await provider.selectLaunchConfigsForSpawn({ workerPool, toSpawn: 1 });
      assert.deepEqual([], configs);

      const monitor = await helper.load('monitor');
      const monitorErrors = monitor.manager.messages.filter(({ Type }) => Type === 'monitor.generic') || [];
      assert.equal(monitorErrors.length, 1);
      assert.equal(
        monitorErrors[0].Fields.message,
        `No launch configs found for worker pool ${workerPool.workerPoolId}`
      );
      monitor.manager.reset();
    });
  });

  suite('adjustLaunchConfigWeights', () => {
    let provider;
    let sandbox;

    setup(async () => {
      provider = await createProvider();
      sandbox = sinon.createSandbox();
      const configs = ['a', 'b'].map(launchConfigId => ({
        launchConfig: { launchConfigId, configuration: {} },
        weight: 1,
        remainingCapacity: 10,
      }));
      sandbox.stub(provider.launchConfigSelector, 'forWorkerPool').resolves(new WeightedRandomConfig(configs));
    });

    teardown(() => sandbox.restore());

    const select = async opts =>
      (await provider.selectLaunchConfigsForSpawn({ workerPool: {}, toSpawn: 4, ...opts }))
        .map(lc => lc.launchConfigId)
        .sort();

    test('selects by the adjusted weights', async () => {
      provider.adjustLaunchConfigWeights = async ({ configs }) =>
        configs.map(c => ({ ...c, weight: c.launchConfig.launchConfigId === 'a' ? 1 : 0 }));
      assert.deepEqual(await select(), ['a', 'a', 'a', 'a']);
    });

    test('ignores the adjustment if every adjusted weight is 0', async () => {
      provider.adjustLaunchConfigWeights = async ({ configs }) => configs.map(c => ({ ...c, weight: 0 }));
      assert.equal((await select()).length, 4);
    });

    test('does not adjust when returning all launch configs', async () => {
      const adjust = sandbox.spy(provider, 'adjustLaunchConfigWeights');
      assert.deepEqual(await select({ returnAll: true }), ['a', 'b']);
      assert.equal(adjust.callCount, 0);
    });
  });

  suite('worker metrics', () => {
    let provider;

    suiteSetup(async () => {
      provider = await createProvider();
    });

    const createWorker = async (overrides = {}) => {
      const worker = Worker.fromApi({
        workerPoolId: 'ww/tt',
        workerGroup: 'wg',
        workerId: 'wi',
        providerId: 'testing1',
        created: new Date(Date.now() - 60000),
        expires: taskcluster.fromNow('1 hour'),
        state: Worker.states.REQUESTED,
        capacity: 1,
        launchConfigId: 'lc-1',
        providerData: {},
        ...overrides,
      });
      await worker.create(helper.db);
      return worker;
    };

    test('records registration duration on workerRunning', async () => {
      const worker = await createWorker();

      let metricRecorded = false;
      const originalMetric = monitor.metric.workerRegistrationDuration;
      monitor.metric.workerRegistrationDuration = () => {
        metricRecorded = true;
      };

      monitor.manager.reset();
      await provider.onWorkerRunning({ worker });
      assert.equal(metricRecorded, true);

      const msg = monitor.manager.messages.find(m => m.Type === 'worker-running');
      assert.ok(msg, 'worker-running log event should be emitted');
      assert.equal(msg.Fields.registrationDuration, 60);

      monitor.metric.workerRegistrationDuration = originalMetric;
    });

    test('includes reason on workerStopped log and pulse message', async () => {
      const worker = await createWorker({
        workerId: 'wi-stopped-reason',
        state: Worker.states.RUNNING,
      });

      const originalMetric = monitor.metric.workerLifetime;
      monitor.metric.workerLifetime = () => {};

      monitor.manager.reset();
      await provider.onWorkerStopped({ worker, reason: 'instance TERMINATED' });

      const msg = monitor.manager.messages.find(m => m.Type === 'worker-stopped');
      assert.equal(msg.Fields.reason, 'instance TERMINATED');
      helper.assertPulseMessage(
        'worker-stopped',
        m => m.payload.workerId === 'wi-stopped-reason' && m.payload.reason === 'instance TERMINATED'
      );

      monitor.metric.workerLifetime = originalMetric;
    });

    test('omits reason on workerStopped pulse message when not given', async () => {
      const worker = await createWorker({
        workerId: 'wi-stopped-no-reason',
        state: Worker.states.RUNNING,
      });

      const originalMetric = monitor.metric.workerLifetime;
      monitor.metric.workerLifetime = () => {};

      await provider.onWorkerStopped({ worker });

      helper.assertPulseMessage(
        'worker-stopped',
        m => m.payload.workerId === 'wi-stopped-no-reason' && !('reason' in m.payload)
      );

      monitor.metric.workerLifetime = originalMetric;
    });

    test('workerRemoved persists removedAt and reports runningDuration = registered->removed', async () => {
      // Date.now() is 100 (mocked); registeredAt = 100 - 20000 = -19900.
      // removedAt is captured inside _ensureRemovedAt at Date.now()=100.
      // runningDuration = (100 - (-19900))/1000 = 20s.
      const worker = await createWorker({
        workerId: 'wi-removed',
        state: Worker.states.RUNNING,
        providerData: {
          workerManager: {
            registeredAt: new Date(Date.now() - 20000).toJSON(),
          },
        },
      });

      const originalMetric = monitor.metric.workerLifetime;
      monitor.metric.workerLifetime = () => {};

      monitor.manager.reset();
      await provider.onWorkerRemoved({ worker, reason: 'test-reason' });

      const msg = monitor.manager.messages.find(m => m.Type === 'worker-removed');
      assert.ok(msg, 'worker-removed log event should be emitted');
      assert.equal(msg.Fields.workerAge, 60);
      assert.equal(msg.Fields.runningDuration, 20, 'runningDuration = registered -> removed');
      assert.equal(
        msg.Fields.deprovisionDuration,
        undefined,
        'workerRemoved must NOT report deprovisionDuration (no value at remove time)'
      );

      // removedAt must be persisted (set-once) in providerData
      const reloaded = await Worker.get(helper.db, {
        workerPoolId: worker.workerPoolId,
        workerGroup: worker.workerGroup,
        workerId: worker.workerId,
      });
      assert.ok(
        reloaded.providerData?.workerManager?.removedAt,
        'removedAt should be persisted in providerData.workerManager'
      );

      monitor.metric.workerLifetime = originalMetric;
    });

    test('workerStopped without prior removedAt reports runningDuration and no deprovisionDuration', async () => {
      // Worker stopped directly (provider observed resources gone without an
      // earlier removal request) still reports runningDuration registered->stop,
      // matching the pre-existing workerStopped behavior; deprovisionDuration
      // stays null because no removal was observed.
      const worker = await createWorker({
        workerId: 'wi-stopped-noremove',
        state: Worker.states.RUNNING,
        providerData: {
          workerManager: {
            registeredAt: new Date(Date.now() - 30000).toJSON(),
          },
        },
      });

      const originalMetric = monitor.metric.workerLifetime;
      monitor.metric.workerLifetime = () => {};

      monitor.manager.reset();
      await provider.onWorkerStopped({ worker });

      const msg = monitor.manager.messages.find(m => m.Type === 'worker-stopped');
      assert.ok(msg, 'worker-stopped log event should be emitted');
      assert.equal(msg.Fields.workerAge, 60);
      assert.equal(msg.Fields.runningDuration, 30, 'runningDuration falls back to registered -> stopped');
      assert.equal(msg.Fields.deprovisionDuration, null, 'deprovisionDuration null when no removedAt');

      monitor.metric.workerLifetime = originalMetric;
    });

    test('workerStopped with prior removedAt reports both durations anchored at removedAt', async () => {
      // Date.now()=100; registeredAt=50, removedAt=70.
      // _ensureStoppedAt captures stoppedAt=100 inside onWorkerStopped.
      // runningDuration = (70-50)/1000 = 0.02 (anchored at remove, not stop).
      // deprovisionDuration = (100-70)/1000 = 0.03 (the real deprovision gap).
      const worker = await createWorker({
        workerId: 'wi-stopped-removed',
        state: Worker.states.STOPPING,
        providerData: {
          workerManager: {
            registeredAt: new Date(50).toJSON(),
            removedAt: new Date(70).toJSON(),
          },
        },
      });

      const originalMetric = monitor.metric.workerLifetime;
      monitor.metric.workerLifetime = () => {};

      monitor.manager.reset();
      await provider.onWorkerStopped({ worker });

      const msg = monitor.manager.messages.find(m => m.Type === 'worker-stopped');
      assert.ok(msg, 'worker-stopped log event should be emitted');
      assert.equal(
        msg.Fields.runningDuration,
        (70 - 50) / 1000,
        'runningDuration anchored at removedAt, not stoppedAt'
      );
      assert.equal(
        msg.Fields.deprovisionDuration,
        (100 - 70) / 1000,
        'deprovisionDuration reflects the remove -> stop gap'
      );

      monitor.metric.workerLifetime = originalMetric;
    });

    test('omits runningDuration when worker never registered', async () => {
      const worker = await createWorker({
        workerId: 'wi-never-reg',
        state: Worker.states.REQUESTED,
      });

      const originalMetric = monitor.metric.workerRegistrationFailure;
      monitor.metric.workerRegistrationFailure = () => {};

      monitor.manager.reset();
      await provider.onWorkerStopped({ worker });

      const msg = monitor.manager.messages.find(m => m.Type === 'worker-stopped');
      assert.ok(msg, 'worker-stopped log event should be emitted');
      assert.equal(msg.Fields.workerAge, 60);
      assert.equal(msg.Fields.runningDuration, null);
      assert.equal(msg.Fields.deprovisionDuration, null);

      monitor.metric.workerRegistrationFailure = originalMetric;
    });

    test('records lifetime on workerStopped', async () => {
      const worker = await createWorker({
        workerId: 'wi2',
        state: Worker.states.RUNNING,
        providerData: {
          workerManager: {
            registeredAt: new Date(Date.now() - 60000).toJSON(),
          },
        },
      });

      let metricRecorded = false;
      const originalMetric = monitor.metric.workerLifetime;
      monitor.metric.workerLifetime = () => {
        metricRecorded = true;
      };

      await provider.onWorkerStopped({ worker });
      assert.equal(metricRecorded, true);

      monitor.metric.workerLifetime = originalMetric;
    });

    test('records registration failure when worker never registered', async () => {
      const worker = await createWorker({ workerId: 'wi3' });

      let metricRecorded = false;
      const originalMetric = monitor.metric.workerRegistrationFailure;
      monitor.metric.workerRegistrationFailure = () => {
        metricRecorded = true;
      };

      await provider.onWorkerStopped({ worker });
      assert.equal(metricRecorded, true);

      monitor.metric.workerRegistrationFailure = originalMetric;
    });

    test('does not double-record lifetime', async () => {
      const worker = await createWorker({
        workerId: 'wi4',
        state: Worker.states.RUNNING,
        providerData: {
          workerManager: {
            registeredAt: new Date(Date.now() - 60000).toJSON(),
            lifetimeRecorded: true,
          },
        },
      });

      let metricRecorded = false;
      const originalMetric = monitor.metric.workerLifetime;
      monitor.metric.workerLifetime = () => {
        metricRecorded = true;
      };

      await provider.onWorkerStopped({ worker });
      assert.equal(metricRecorded, false);

      monitor.metric.workerLifetime = originalMetric;
    });

    test('does not double-record lifetime for legacy stoppedAt-only providerData', async () => {
      const worker = await createWorker({
        workerId: 'wi4-legacy',
        state: Worker.states.RUNNING,
        providerData: {
          workerManager: {
            registeredAt: new Date(Date.now() - 60000).toJSON(),
            stoppedAt: new Date(Date.now() - 30000).toJSON(),
            previousState: Worker.states.RUNNING,
          },
        },
      });

      let metricRecorded = false;
      const originalMetric = monitor.metric.workerLifetime;
      monitor.metric.workerLifetime = () => {
        metricRecorded = true;
      };

      await provider.onWorkerStopped({ worker });
      assert.equal(metricRecorded, false);

      monitor.metric.workerLifetime = originalMetric;
    });

    test('sequential remove then stop: both report the same removedAt-anchored runningDuration; stop reports a real deprovisionDuration (INV-1)', async () => {
      // registeredAt = 100 - 50000 = -49900.
      // onWorkerRemoved captures removedAt = 100; runningDuration = 50s.
      // Time advances; onWorkerStopped captures stoppedAt = 200.
      // runningDuration stays 50s (anchored at removedAt, NOT re-anchored at stop).
      // deprovisionDuration = (200-100)/1000 = 0.1s (the gap is preserved).
      const worker = await createWorker({
        workerId: 'wi-consistency',
        state: Worker.states.RUNNING,
        providerData: {
          workerManager: {
            registeredAt: new Date(Date.now() - 50000).toJSON(),
          },
        },
      });

      const originalMetric = monitor.metric.workerLifetime;
      monitor.metric.workerLifetime = () => {};

      monitor.manager.reset();
      await provider.onWorkerRemoved({ worker, reason: 'test-reason' });

      // Advance time before the second terminal event (the deprovision gap)
      Date.now = () => 200;
      await provider.onWorkerStopped({ worker });

      const removedMsg = monitor.manager.messages.find(m => m.Type === 'worker-removed');
      const stoppedMsg = monitor.manager.messages.find(m => m.Type === 'worker-stopped');
      assert.ok(removedMsg, 'worker-removed log event should be emitted');
      assert.ok(stoppedMsg, 'worker-stopped log event should be emitted');
      assert.equal(removedMsg.Fields.runningDuration, 50, 'removed: runningDuration registered->removed');
      assert.equal(
        stoppedMsg.Fields.runningDuration,
        50,
        'stopped: runningDuration anchored at removedAt, not stoppedAt'
      );
      assert.equal(
        stoppedMsg.Fields.deprovisionDuration,
        (200 - 100) / 1000,
        'stopped: deprovisionDuration reflects the real remove->stop gap'
      );

      monitor.metric.workerLifetime = originalMetric;
    });

    test('_ensureRemovedAt is set-once under concurrent etag contention (INV-2/INV-5)', async () => {
      // Two independently-loaded Worker instances for the same DB row share the
      // initial etag but diverge in-memory, so the second update hits P0004 and
      // retries. Both must end up with the SAME persisted removedAt (the
      // winner's), not each one's own Date.now().
      //
      // An INCREMENTING clock is used so each caller observes a different
      // Date.now() — under the rejected (return-local-now) design the two
      // returns would differ and this assertion would FAIL. Only by re-reading
      // the persisted value do both callers converge on the winner's ms.
      const originalNow = Date.now;
      let clock = 100;
      Date.now = () => clock++;
      try {
        const worker = await createWorker({
          workerId: 'wi-setonce-race',
          state: Worker.states.RUNNING,
          providerData: {
            workerManager: {
              registeredAt: new Date(100 - 10000).toJSON(),
            },
          },
        });

        // Two independent views of the same row, same etag, no removedAt yet
        const a = await Worker.get(helper.db, {
          workerPoolId: worker.workerPoolId,
          workerGroup: worker.workerGroup,
          workerId: worker.workerId,
        });
        const b = await Worker.get(helper.db, {
          workerPoolId: worker.workerPoolId,
          workerGroup: worker.workerGroup,
          workerId: worker.workerId,
        });

        const [removedAtA, removedAtB] = await Promise.all([
          provider._ensureRemovedAt(a),
          provider._ensureRemovedAt(b),
        ]);

        assert.equal(
          removedAtA,
          removedAtB,
          'concurrent _ensureRemovedAt calls must return identical ms (winner writes once, loser reads it back)'
        );

        // Reload and confirm the persisted value matches both returned values
        const reloaded = await Worker.get(helper.db, {
          workerPoolId: worker.workerPoolId,
          workerGroup: worker.workerGroup,
          workerId: worker.workerId,
        });
        const persistedMs = Provider.timestampToMs(reloaded.providerData?.workerManager?.removedAt);
        assert.equal(persistedMs, removedAtA, 'persisted removedAt must equal the (single) returned value');
      } finally {
        Date.now = originalNow;
      }
    });

    test('concurrent onWorkerRemoved + onWorkerStopped cannot emit different first timestamps (INV-5)', async () => {
      // The decisive INV-5 test: two independent Worker instances of the same
      // row, fired concurrently via Promise.all so the underlying worker.update
      // calls race on etag. Both terminal log lines must report the SAME
      // removedAt-anchored runningDuration (the winner's), and workerStopped
      // must report a real deprovisionDuration.
      //
      // An INCREMENTING clock makes the loser's local Date.now() differ from
      // the winner's persisted removedAt, so the runningDuration-equality
      // assertion is meaningful: under the rejected design (each event anchored
      // to its own first-write now) the two durations would diverge and FAIL.
      const originalNow = Date.now;
      let clock = 100;
      Date.now = () => clock++;
      try {
        const worker = await createWorker({
          workerId: 'wi-remove-stop-race',
          state: Worker.states.RUNNING,
          providerData: {
            workerManager: {
              registeredAt: new Date(100 - 40000).toJSON(),
            },
          },
        });

        const originalMetric = monitor.metric.workerLifetime;
        monitor.metric.workerLifetime = () => {};

        // Two independent views of the same row
        const a = await Worker.get(helper.db, {
          workerPoolId: worker.workerPoolId,
          workerGroup: worker.workerGroup,
          workerId: worker.workerId,
        });
        const b = await Worker.get(helper.db, {
          workerPoolId: worker.workerPoolId,
          workerGroup: worker.workerGroup,
          workerId: worker.workerId,
        });

        monitor.manager.reset();
        await Promise.all([
          provider.onWorkerRemoved({ worker: a, reason: 'concurrent' }),
          provider.onWorkerStopped({ worker: b }),
        ]);

        const removedMsg = monitor.manager.messages.find(m => m.Type === 'worker-removed');
        const stoppedMsg = monitor.manager.messages.find(m => m.Type === 'worker-stopped');
        assert.ok(removedMsg, 'worker-removed log event should be emitted');
        assert.ok(stoppedMsg, 'worker-stopped log event should be emitted');

        // remove always persists removedAt, so workerRemoved always reports a
        // numeric runningDuration anchored at it.
        assert.ok(
          Number.isFinite(removedMsg.Fields.runningDuration),
          'workerRemoved runningDuration must be a finite number (removedAt is always set)'
        );

        // Under the artificial concurrent race, stop can commit stoppedAt
        // BEFORE remove commits removedAt (stop wins the etag race). In that
        // interleaving the workerStopped view legitimately does not observe
        // removedAt yet and degrades to null (INV-6) — this can never happen
        // in the real lifecycle (remove is scanner cycle N, stop is N+3, so
        // removedAt is long committed). So the deterministic invariant is:
        // workerStopped.runningDuration is null (stop won) OR equals
        // workerRemoved's (remove committed first → both anchored at the same
        // persisted removedAt). The standalone _ensureRemovedAt set-once test
        // deterministically covers the removedAt first-write race (INV-2/INV-5).
        const stoppedDur = stoppedMsg.Fields.runningDuration;
        assert.ok(
          stoppedDur === null || stoppedDur === removedMsg.Fields.runningDuration,
          'workerStopped runningDuration is null (stop won the race) or equals workerRemoved (anchored at the same removedAt)'
        );

        // workerStopped.deprovisionDuration is null (stop won, no removedAt
        // observed) or a real non-negative gap.
        const stoppedDeprov = stoppedMsg.Fields.deprovisionDuration;
        assert.ok(
          stoppedDeprov === null || stoppedDeprov >= 0,
          'workerStopped deprovisionDuration is null or a non-negative value'
        );

        monitor.metric.workerLifetime = originalMetric;
      } finally {
        Date.now = originalNow;
      }
    });

    test('registration failure metric uses state captured at event start', async () => {
      const worker = await createWorker({
        workerId: 'wi4-state-at-event',
        state: Worker.states.REQUESTED,
      });

      let failureRecorded = false;
      const originalMetric = monitor.metric.workerRegistrationFailure;
      monitor.metric.workerRegistrationFailure = () => {
        failureRecorded = true;
      };

      const originalPublish = provider.publisher.workerStopped;
      provider.publisher.workerStopped = async () => {
        // Simulate a concurrent state transition before metrics are recorded.
        worker.state = Worker.states.STOPPING;
      };

      try {
        await provider.onWorkerStopped({ worker });
      } finally {
        provider.publisher.workerStopped = originalPublish;
        monitor.metric.workerRegistrationFailure = originalMetric;
      }

      assert.equal(failureRecorded, true, 'registration failure uses state captured at event start');
    });

    test('legacy stoppedAt-only row: onWorkerRemoved does not double-record lifetime or emit negative duration', async () => {
      const worker = await createWorker({
        workerId: 'wi4-legacy-remove',
        state: Worker.states.STOPPING,
        providerData: {
          workerManager: {
            registeredAt: new Date(Date.now() - 60000).toJSON(),
            stoppedAt: new Date(Date.now() - 30000).toJSON(),
            previousState: Worker.states.RUNNING,
          },
        },
      });

      let lifetimeRecorded = false;
      const originalMetric = monitor.metric.workerLifetime;
      monitor.metric.workerLifetime = () => {
        lifetimeRecorded = true;
      };

      try {
        monitor.manager.reset();
        await provider.onWorkerRemoved({ worker, reason: 'legacy-remove' });
        await provider.onWorkerStopped({ worker });

        assert.equal(lifetimeRecorded, false, 'legacy stoppedAt means lifetime was already recorded');
      } finally {
        monitor.metric.workerLifetime = originalMetric;
      }

      const removedMsg = monitor.manager.messages.find(m => m.Type === 'worker-removed');
      const stoppedMsg = monitor.manager.messages.find(m => m.Type === 'worker-stopped');
      assert.ok(removedMsg, 'worker-removed log event should be emitted');
      assert.ok(stoppedMsg, 'worker-stopped log event should be emitted');
      assert.equal(removedMsg.Fields.runningDuration, 30, 'removed uses legacy stoppedAt when removedAt is absent');
      assert.equal(stoppedMsg.Fields.runningDuration, 30, 'stopped keeps the same anchored runningDuration');
      assert.equal(stoppedMsg.Fields.deprovisionDuration, null, 'no negative deprovisionDuration for legacy rows');

      const reloaded = await Worker.get(helper.db, {
        workerPoolId: worker.workerPoolId,
        workerGroup: worker.workerGroup,
        workerId: worker.workerId,
      });
      assert.equal(
        reloaded.providerData?.workerManager?.removedAt,
        undefined,
        'removedAt is not recorded after an existing stoppedAt'
      );
    });

    test('retrying a failed publish still records lifetime exactly once', async () => {
      const worker = await createWorker({
        workerId: 'wi4-publish-retry',
        state: Worker.states.RUNNING,
        providerData: {
          workerManager: {
            registeredAt: new Date(Date.now() - 30000).toJSON(),
          },
        },
      });

      let lifetimeCount = 0;
      const originalMetric = monitor.metric.workerLifetime;
      monitor.metric.workerLifetime = () => {
        lifetimeCount += 1;
      };

      const originalPublish = provider.publisher.workerStopped;
      let failedOnce = false;
      provider.publisher.workerStopped = async () => {
        if (!failedOnce) {
          failedOnce = true;
          throw new Error('publish failed');
        }
      };

      try {
        await assert.rejects(() => provider.onWorkerStopped({ worker }), /publish failed/);
        await provider.onWorkerStopped({ worker });
      } finally {
        provider.publisher.workerStopped = originalPublish;
        monitor.metric.workerLifetime = originalMetric;
      }

      assert.equal(lifetimeCount, 1, 'lifetime metric recorded exactly once after retry');
    });
  });
});
