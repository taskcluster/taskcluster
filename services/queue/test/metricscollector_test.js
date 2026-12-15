import assert from 'node:assert/strict';
import { MonitorManager } from '@taskcluster/lib-monitor';
import testing from '@taskcluster/lib-testing';
import WorkerMetricsCollector from '../src/metricscollector.js';
import '../src/monitor.js';

suite(testing.suiteName(), () => {
  test('queues that disappear are dropped, listed queues report 0', async () => {
    const monitor = MonitorManager.setup({
      serviceName: 'queue',
      fake: true,
      prometheusConfig: { server: {} },
    });
    const queues = [
      {
        task_queue_id: 'prov/listed',
        expires: new Date(),
        last_date_active: new Date(),
        description: '',
        stability: 'experimental',
      },
    ];
    let stats = [
      { task_queue_id: 'prov/listed', pending_count: 5, claimed_count: 2, worker_count: 7, quarantined_count: 1 },
      { task_queue_id: 'prov/gone', pending_count: 22, claimed_count: 3, worker_count: 10, quarantined_count: 2 },
    ];
    const db = {
      fns: {
        get_task_queues: async () => queues,
        queue_worker_stats: async () => stats,
      },
    };
    const collector = new WorkerMetricsCollector({
      db,
      queueService: {},
      monitor,
      ownName: 'test',
      pollingDelay: 1000,
    });

    await collector.collectMetrics();
    const before = await monitor.manager._prometheus.metricsJson('totals');

    stats = [];
    await collector.collectMetrics();
    const after = await monitor.manager._prometheus.metricsJson('totals');

    const expected = [
      ['queue_pending_tasks', 22, 5],
      ['queue_claimed_tasks', 3, 2],
      ['queue_workers_total', 10, 7],
      ['queue_quarantined_workers', 2, 1],
      ['queue_running_workers', 3, 2],
      ['queue_idle_workers', 5, 4],
    ];
    const getValue = (metrics, name, workerType) =>
      metrics
        .find(metric => metric.name === name)
        ?.values.find(({ labels }) => labels.provisionerId === 'prov' && labels.workerType === workerType)?.value;

    for (const [name, gone, listed] of expected) {
      assert.equal(getValue(before, name, 'gone'), gone, `${name} for prov/gone before collection`);
      assert.equal(getValue(before, name, 'listed'), listed, `${name} for prov/listed before collection`);
      assert.equal(getValue(after, name, 'gone'), undefined, `${name} for prov/gone after collection`);
      assert.equal(getValue(after, name, 'listed'), 0, `${name} for prov/listed after collection`);
    }
  });
});
