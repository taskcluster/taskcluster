import assert from 'node:assert/strict';
import { MonitorManager } from '@taskcluster/lib-monitor';
import testing from '@taskcluster/lib-testing';
import { Worker } from '../src/data.js';
import { Estimator } from '../src/estimator.js';
import { AwsProvider } from '../src/providers/aws.js';
import { AzureProvider } from '../src/providers/azure/index.js';
import { GoogleProvider } from '../src/providers/google.js';
import { Provisioner } from '../src/provisioner.js';
import { WorkerScanner } from '../src/worker-scanner.js';
import '../src/monitor.js';

suite(testing.suiteName(), () => {
  const providerId = 'test-cloud';
  const currentPool = 'test/current';
  const gonePool = 'test/gone';
  const pool = workerPoolId => ({
    worker_pool_id: workerPoolId,
    provider_id: providerId,
    previous_provider_ids: [],
    provider_data: { [providerId]: {} },
    config: { minCapacity: 0, maxCapacity: 20, launchConfigs: [] },
  });
  const worker = (workerPoolId, group, capacity) => ({
    worker_pool_id: workerPoolId,
    worker_group: group,
    worker_id: group,
    provider_id: providerId,
    capacity,
    state: Worker.states.RUNNING,
    created: new Date(),
    expires: new Date(Date.now() + 14 * 86400_000),
  });

  let monitor;
  setup(() => {
    monitor = MonitorManager.setup({
      serviceName: 'worker-manager',
      fake: true,
      prometheusConfig: {},
    });
    monitor.metric.azureRateLimitRemaining(17, {
      providerId,
      limitType: 'reads',
    });
  });
  const samples = async (registry, name) => {
    const metrics = await monitor.manager._prometheus.metricsJson(registry);
    return metrics.find(metric => metric.name === `worker_manager_${name}`).values;
  };
  const providers = provider => ({
    forAll: async fn => fn(provider),
    get: () => provider,
  });

  test('provisioning publishes a complete snapshot after the pass and drops missing pools and groups', async () => {
    let pools = [pool(currentPool), pool(gonePool)];
    let workers = [worker(currentPool, 'gone-group', 4), worker(currentPool, 'current-group', 2)];
    let pendingTasks = 6;
    let checkBeforePublish = async () => {};
    const estimator = new Estimator({
      monitor,
      queue: {
        taskQueueCounts: async () => ({ pendingTasks, claimedTasks: 0 }),
      },
    });
    const provider = {
      providerId,
      estimator,
      prepare: async () => {},
      provision: AwsProvider.prototype.provision,
      cleanup: () => checkBeforePublish(),
    };
    const provisioner = new Provisioner({
      monitor,
      estimator,
      ownName: 'test',
      providers: providers(provider),
      db: {
        fns: {
          get_worker_pools_with_launch_configs: async () => pools,
          get_non_stopped_workers_with_launch_config_scanner_after: async ({
            worker_pool_id_in,
            after_worker_id_in,
          }) => (after_worker_id_in ? [] : workers.filter(row => row.worker_pool_id === worker_pool_id_in)),
          get_worker_pool_error_launch_configs_2: async () => [],
        },
      },
    });

    await provisioner.provision();
    const before = await samples('provision', 'pending_tasks');
    assert.equal(before.length, 2);

    pools = [pool(currentPool)];
    workers = [worker(currentPool, 'current-group', 3)];
    pendingTasks = 0;
    // nothing is visible until the pass finishes
    checkBeforePublish = async () => assert.deepEqual(await samples('provision', 'pending_tasks'), before);
    await provisioner.provision();

    assert.deepEqual(await samples('provision', 'pending_tasks'), [
      { labels: { workerPoolId: currentPool, providerId }, value: 0 },
    ]);
    assert.deepEqual(await samples('provision', 'existing_capacity'), [
      {
        labels: {
          workerPoolId: currentPool,
          providerId,
          workerGroup: 'current-group',
        },
        value: 3,
      },
    ]);
    assert.equal((await samples('provision', 'azure_ratelimit_remaining'))[0].value, 17);
  });

  for (const Provider of [AwsProvider, AzureProvider, GoogleProvider]) {
    test(`${Provider.name} scanning refreshes errors, termination reasons, and the total across groups`, async () => {
      let shouldTerminate = true;
      let withErrors = true;
      let workers = [
        worker(currentPool, 'group-a', 3),
        worker(currentPool, 'group-b', 5),
        worker(gonePool, 'group-a', 2),
      ];
      const poolLabels = { workerPoolId: currentPool, providerId };
      const db = {
        fns: {
          get_worker_pool_with_launch_configs: async workerPoolId => [pool(workerPoolId)],
          get_worker_pool_launch_configs: async () => [],
          get_non_stopped_workers_with_launch_config_scanner_after: async ({ after_worker_id_in }) =>
            after_worker_id_in
              ? []
              : workers.map(row => ({
                  ...row,
                  provider_data: {
                    shouldTerminate: {
                      terminate: shouldTerminate,
                      reason: shouldTerminate ? 'over capacity' : 'needed',
                    },
                  },
                })),
        },
      };
      const provider = {
        providerId,
        providerType: Provider.name,
        monitor,
        db,
        scanPrepare: Provider.prototype.scanPrepare,
        scanCleanup: Provider.prototype.scanCleanup,
        checkWorker: async ({ worker }) => {
          provider.seen[worker.workerPoolId] = (provider.seen[worker.workerPoolId] || 0) + worker.capacity;
          if (provider.errors) {
            provider.errors[worker.workerPoolId] = withErrors ? [{ message: 'scan error' }] : [];
          }
        },
        reportError: async () => {},
      };
      const scanner = new WorkerScanner({
        monitor,
        ownName: 'test',
        db,
        providers: providers(provider),
        estimator: { targetCapacity: async () => (shouldTerminate ? 0 : 20) },
      });

      await scanner.scan();
      assert.deepEqual(await samples('scan', 'worker_pool_scan_seen_workers'), [
        { labels: poolLabels, value: 8 },
        { labels: { workerPoolId: gonePool, providerId }, value: 2 },
      ]);
      assert.equal((await samples('scan', 'worker_pool_scan_errors')).length, Provider === AwsProvider ? 0 : 2);
      assert.equal((await samples('scan', 'workers_to_terminate')).length, 2);

      workers = [worker(currentPool, 'group-a', 3)];
      withErrors = false;
      shouldTerminate = false;
      await scanner.scan();
      assert.deepEqual(await samples('scan', 'worker_pool_scan_seen_workers'), [{ labels: poolLabels, value: 3 }]);
      assert.deepEqual(
        await samples('scan', 'worker_pool_scan_errors'),
        Provider === GoogleProvider ? [{ labels: poolLabels, value: 0 }] : []
      );
      assert.deepEqual(await samples('scan', 'workers_to_terminate'), []);
      assert.equal((await samples('scan', 'azure_ratelimit_remaining'))[0].value, 17);
    });
  }
});
