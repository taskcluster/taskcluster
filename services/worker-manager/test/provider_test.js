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

    test('report errors (w/ email that fails to send)', async () => {
      const workerPool = await createWP({ emailOnError: true });
      const errorDetails = {
        workerPool,
        kind: 'something-error',
        title: 'And Error about Something',
        description: 'the email about this cannot be sent',
        notify: helper.notify,
        WorkerPoolError: WorkerPoolError,
      };

      const email = sinon.stub(provider.notify, 'email').rejects(new Error('uhoh'));
      try {
        await provider.reportError(errorDetails);
      } finally {
        email.restore();
      }

      const errors = await helper.db.fns.get_worker_pool_errors_for_worker_pool2(null, 'ww/tt', null, null, null);
      assert.equal(errors.length, 1);
      assert.equal(errors[0].worker_pool_id, 'ww/tt');
      helper.assertPulseMessage('worker-pool-error', m => m.payload.errorId === errors[0].error_id);
      assert(monitor.manager.messages.some(({ Type }) => Type === 'worker-error'));

      // the failure to send the email is itself reported
      assert.equal(monitor.manager.messages.filter(({ Fields }) => Fields.message === 'uhoh').length, 1);
      monitor.manager.reset();

      // the unsent email does not count as a duplicate, so the next occurrence is emailed
      await provider.reportError(errorDetails);
      assert.equal(helper.notify.emails.length, 1);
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
    let metricCalls;
    let savedMetrics;

    suiteSetup(async () => {
      provider = await createProvider();
    });

    setup(() => {
      monitor.manager.reset();
      metricCalls = {};
      savedMetrics = {};
      for (const name of ['workerLifetime', 'workerRegistrationFailure', 'workerRegistrationDuration']) {
        metricCalls[name] = [];
        savedMetrics[name] = monitor.metric[name];
        monitor.metric[name] = (...args) => metricCalls[name].push(args);
      }
    });

    teardown(() => {
      for (const [name, fn] of Object.entries(savedMetrics)) {
        monitor.metric[name] = fn;
      }
    });

    const iso = ms => new Date(ms).toJSON();

    const createWorker = async ({ workerManager, providerData, ...overrides } = {}) => {
      const worker = Worker.fromApi({
        workerPoolId: 'ww/tt',
        workerGroup: 'wg',
        workerId: 'wi',
        providerId: 'testing1',
        created: new Date(Date.now() - 60000),
        expires: taskcluster.fromNow('1 hour'),
        state: Worker.states.RUNNING,
        capacity: 1,
        launchConfigId: 'lc-1',
        ...overrides,
        providerData: {
          ...providerData,
          ...(workerManager ? { workerManager } : {}),
        },
      });
      await worker.create(helper.db);
      return worker;
    };

    const reloadWorker = worker =>
      Worker.get(helper.db, {
        workerPoolId: worker.workerPoolId,
        workerGroup: worker.workerGroup,
        workerId: worker.workerId,
      });
    const findLog = type => monitor.manager.messages.find(m => m.Type === type);

    test('records registration duration on workerRunning', async () => {
      const worker = await createWorker();
      await provider.onWorkerRunning({ worker });

      assert.equal(metricCalls.workerRegistrationDuration.length, 1);
      const msg = findLog('worker-running');
      assert.ok(msg, 'worker-running log event should be emitted');
      assert.equal(msg.Fields.registrationDuration, 60);
    });

    test('includes reason on workerStopped log and pulse message', async () => {
      const worker = await createWorker();
      await provider.onWorkerStopped({ worker, reason: 'instance TERMINATED' });

      const msg = findLog('worker-stopped');
      assert.ok(msg, 'worker-stopped log event should be emitted');
      assert.equal(msg.Fields.reason, 'instance TERMINATED');
      helper.assertPulseMessage(
        'worker-stopped',
        m => m.payload.workerId === worker.workerId && m.payload.reason === 'instance TERMINATED'
      );
    });

    test('omits reason on workerStopped pulse message when not given', async () => {
      const worker = await createWorker();
      await provider.onWorkerStopped({ worker });

      helper.assertPulseMessage(
        'worker-stopped',
        m => m.payload.workerId === worker.workerId && !('reason' in m.payload)
      );
    });

    test('workerRemoved persists removedAt and reports runningDuration = registered->removed', async () => {
      const worker = await createWorker({ workerManager: { registeredAt: iso(Date.now() - 20000) } });
      await provider.onWorkerRemoved({ worker, reason: 'test-reason' });

      const msg = findLog('worker-removed');
      assert.ok(msg, 'worker-removed log event should be emitted');
      assert.equal(msg.Fields.workerAge, 60);
      assert.equal(msg.Fields.runningDuration, 20, 'runningDuration = registered -> removed');
      assert.equal(msg.Fields.deprovisionDuration, undefined, 'workerRemoved must NOT report deprovisionDuration');
      assert.equal((await reloadWorker(worker)).providerData?.workerManager?.removedAt, iso(100));
    });

    test('workerStopped without prior removedAt reports runningDuration and no deprovisionDuration', async () => {
      const worker = await createWorker({ workerManager: { registeredAt: iso(Date.now() - 30000) } });
      await provider.onWorkerStopped({ worker });

      const msg = findLog('worker-stopped');
      assert.ok(msg, 'worker-stopped log event should be emitted');
      assert.equal(msg.Fields.workerAge, 60);
      assert.equal(msg.Fields.runningDuration, 30, 'runningDuration falls back to registered -> stopped');
      assert.equal(msg.Fields.deprovisionDuration, null, 'deprovisionDuration null when no removedAt');
    });

    test('workerStopped with prior removedAt reports both durations anchored at removedAt', async () => {
      const worker = await createWorker({
        state: Worker.states.STOPPING,
        workerManager: { registeredAt: iso(50), removedAt: iso(70) },
      });
      await provider.onWorkerStopped({ worker });

      const msg = findLog('worker-stopped');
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
    });

    test('omits runningDuration when worker never registered', async () => {
      const worker = await createWorker({ state: Worker.states.REQUESTED });
      await provider.onWorkerStopped({ worker });

      const msg = findLog('worker-stopped');
      assert.ok(msg, 'worker-stopped log event should be emitted');
      assert.equal(msg.Fields.workerAge, 60);
      assert.equal(msg.Fields.runningDuration, null);
      assert.equal(msg.Fields.deprovisionDuration, null);
    });

    test('records lifetime on workerStopped', async () => {
      const worker = await createWorker({ workerManager: { registeredAt: iso(Date.now() - 60000) } });
      await provider.onWorkerStopped({ worker });

      assert.equal(metricCalls.workerLifetime.length, 1);
      assert.equal(metricCalls.workerLifetime[0][0], 60);
    });

    test('records registration failure when worker never registered', async () => {
      const worker = await createWorker({ state: Worker.states.REQUESTED });
      await provider.onWorkerStopped({ worker });

      assert.equal(metricCalls.workerRegistrationFailure.length, 1);
    });

    test('does not double-record lifetime', async () => {
      const worker = await createWorker({
        workerManager: { registeredAt: iso(Date.now() - 60000), lifetimeRecorded: true },
      });
      await provider.onWorkerStopped({ worker });

      assert.equal(metricCalls.workerLifetime.length, 0);
    });

    test('does not double-record lifetime for legacy stoppedAt-only providerData', async () => {
      const worker = await createWorker({
        workerManager: {
          registeredAt: iso(Date.now() - 60000),
          stoppedAt: iso(Date.now() - 30000),
          previousState: Worker.states.RUNNING,
        },
      });
      await provider.onWorkerStopped({ worker });

      assert.equal(metricCalls.workerLifetime.length, 0);
      assert.equal((await reloadWorker(worker)).providerData.workerManager.lifetimeRecorded, true);
    });

    test('sequential remove then stop: both report removedAt-anchored runningDuration and stop reports deprovisionDuration (INV-1)', async () => {
      const worker = await createWorker({ workerManager: { registeredAt: iso(Date.now() - 50000) } });
      await provider.onWorkerRemoved({ worker, reason: 'test-reason' });
      Date.now = () => 200;
      await provider.onWorkerStopped({ worker });

      const removedMsg = findLog('worker-removed');
      const stoppedMsg = findLog('worker-stopped');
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
      assert.equal(metricCalls.workerLifetime.length, 1);
    });

    test('_ensureTerminalTimestamp is set-once under concurrent etag contention (INV-2/INV-5)', async () => {
      const originalNow = Date.now;
      let clock = 100;
      Date.now = () => clock++;
      try {
        const worker = await createWorker({ workerManager: { registeredAt: iso(100 - 10000) } });
        const a = await reloadWorker(worker);
        const b = await reloadWorker(worker);

        const [removedAtA, removedAtB] = await Promise.all([
          provider._ensureTerminalTimestamp(a, 'removedAt'),
          provider._ensureTerminalTimestamp(b, 'removedAt'),
        ]);

        assert.equal(
          removedAtA,
          removedAtB,
          'concurrent calls must return identical ms (winner writes once, loser reads it back)'
        );
        const persistedMs = Provider.timestampToMs((await reloadWorker(worker)).providerData?.workerManager?.removedAt);
        assert.equal(persistedMs, removedAtA, 'persisted removedAt must equal the returned value');
      } finally {
        Date.now = originalNow;
      }
    });

    test('concurrent onWorkerRemoved + onWorkerStopped cannot emit different first timestamps (INV-5)', async () => {
      const originalNow = Date.now;
      let clock = 100;
      Date.now = () => clock++;
      try {
        const worker = await createWorker({ workerManager: { registeredAt: iso(100 - 40000) } });
        const a = await reloadWorker(worker);
        const b = await reloadWorker(worker);

        await Promise.all([
          provider.onWorkerRemoved({ worker: a, reason: 'concurrent' }),
          provider.onWorkerStopped({ worker: b }),
        ]);

        const removedMsg = findLog('worker-removed');
        const stoppedMsg = findLog('worker-stopped');
        assert.ok(removedMsg, 'worker-removed log event should be emitted');
        assert.ok(stoppedMsg, 'worker-stopped log event should be emitted');
        assert.ok(
          Number.isFinite(removedMsg.Fields.runningDuration),
          'workerRemoved runningDuration must be finite (removedAt is always set)'
        );
        const stoppedDur = stoppedMsg.Fields.runningDuration;
        assert.ok(
          stoppedDur === null || stoppedDur === removedMsg.Fields.runningDuration,
          'stopped runningDuration is null (stop won) or matches removed (same removedAt)'
        );
        const stoppedDeprov = stoppedMsg.Fields.deprovisionDuration;
        assert.ok(stoppedDeprov === null || stoppedDeprov >= 0, 'stopped deprovisionDuration is null or non-negative');
        assert.equal(metricCalls.workerLifetime.length, 1, 'lifetime metric recorded exactly once');
      } finally {
        Date.now = originalNow;
      }
    });

    test('registration failure metric uses state captured at event start', async () => {
      const worker = await createWorker({ state: Worker.states.REQUESTED });
      const originalPublish = provider.publisher.workerStopped;
      provider.publisher.workerStopped = async () => {
        worker.state = Worker.states.STOPPING;
      };

      try {
        await provider.onWorkerStopped({ worker });
      } finally {
        provider.publisher.workerStopped = originalPublish;
      }

      assert.equal(metricCalls.workerRegistrationFailure.length, 1, 'registration failure uses event-start state');
    });

    test('legacy stoppedAt-only row: onWorkerRemoved does not double-record lifetime or emit negative duration', async () => {
      const worker = await createWorker({
        state: Worker.states.STOPPING,
        workerManager: {
          registeredAt: iso(Date.now() - 60000),
          stoppedAt: iso(Date.now() - 30000),
          previousState: Worker.states.RUNNING,
        },
      });
      await provider.onWorkerRemoved({ worker, reason: 'legacy-remove' });
      await provider.onWorkerStopped({ worker });

      assert.equal(metricCalls.workerLifetime.length, 0, 'legacy stoppedAt means lifetime was already recorded');
      const removedMsg = findLog('worker-removed');
      const stoppedMsg = findLog('worker-stopped');
      assert.ok(removedMsg, 'worker-removed log event should be emitted');
      assert.ok(stoppedMsg, 'worker-stopped log event should be emitted');
      assert.equal(removedMsg.Fields.runningDuration, 30, 'removed uses legacy stoppedAt when removedAt is absent');
      assert.equal(stoppedMsg.Fields.runningDuration, 30, 'stopped keeps the same anchored runningDuration');
      assert.equal(stoppedMsg.Fields.deprovisionDuration, null, 'no negative deprovisionDuration for legacy rows');
      assert.equal((await reloadWorker(worker)).providerData?.workerManager?.removedAt, undefined);
    });

    test('retrying a failed publish still records lifetime exactly once', async () => {
      const worker = await createWorker({ workerManager: { registeredAt: iso(Date.now() - 30000) } });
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
      }

      assert.equal(metricCalls.workerLifetime.length, 1, 'lifetime metric recorded exactly once after retry');
    });

    test('concurrent onWorkerStopped records lifetime metric exactly once', async () => {
      const worker = await createWorker({ workerManager: { registeredAt: iso(Date.now() - 30000) } });
      const a = await reloadWorker(worker);
      const b = await reloadWorker(worker);

      await Promise.all([provider.onWorkerStopped({ worker: a }), provider.onWorkerStopped({ worker: b })]);

      assert.equal(metricCalls.workerLifetime.length, 1, 'concurrent onWorkerStopped calls must record lifetime once');
    });

    test('reads refreshed registeredAt after timestamp update', async () => {
      const worker = await createWorker({ workerManager: { registeredAt: iso(Date.now() - 30000) } });
      const stale = await reloadWorker(worker);
      const updater = await reloadWorker(worker);
      await updater.update(helper.db, w => {
        w.providerData.workerManager.registeredAt = iso(Date.now() - 10000);
      });

      await provider.onWorkerStopped({ worker: stale });

      const msg = findLog('worker-stopped');
      assert.ok(msg, 'worker-stopped log event should be emitted');
      assert.equal(
        msg.Fields.runningDuration,
        10,
        'runningDuration uses refreshed registeredAt after timestamp update'
      );
    });
  });
});
