import process from 'node:process';
import Iterate from '@taskcluster/lib-iterate';
import { paginatedIterator } from '@taskcluster/lib-postgres';
import { WorkerPool, Worker, WorkerPoolStats } from './data.js';
import { measureTime } from './util.js';
import { fromNow } from '@taskcluster/client';
import { gaugeSnapshot } from './gauge-snapshot.js';

export const PROVISION_GAUGES = [
  'existingCapacity',
  'stoppingCapacity',
  'requestedCapacity',
  'desiredCapacity',
  'totalIdleCapacity',
  'adjustedPendingTasks',
  'pendingTasks',
  'claimedTasks',
];

/**
 * Run all provisioning logic
 */
export class Provisioner {
  /**
   * @param {object} options
   * @param {import('./providers/index.js').Providers} options.providers
   * @param {object} options.iterateConf
   * @param {Worker} options.Worker
   * @param {WorkerPool} options.WorkerPool
   * @param {import('@taskcluster/lib-monitor').Monitor} options.monitor
   * @param {object} options.notify
   * @param {import('@taskcluster/lib-postgres').Database} options.db
   * @param {import('./estimator.js').Estimator} options.estimator - shared estimator that writes the provisioning gauges
   * @param {string} options.ownName
   * @param {number} [options.healthWindowMinutes] - window for recent launch errors and successes
   */
  constructor({
    providers,
    iterateConf,
    Worker,
    WorkerPool,
    monitor,
    notify,
    db,
    estimator,
    ownName,
    healthWindowMinutes = 15,
  }) {
    this.providers = providers;
    this.WorkerPool = WorkerPool;
    this.Worker = Worker;
    this.monitor = monitor;
    this.notify = notify;
    this.db = db;
    this.estimator = estimator;
    this.healthWindowMinutes = healthWindowMinutes;

    // set by terminate() to let the loop finish the pool in progress
    this.stopping = false;
    // how long to wait for the pool in progress before exiting after repeated failures
    this.exitTimeout = 60_000;

    this.iterate = new Iterate({
      maxFailures: 10,
      // avoid new handler start if the old one is still active
      allowOverlap: false,
      // the loop touches the watchdog after each pool, so this means "no pool finished in 10 minutes"
      watchdogTime: 600_000,
      waitTime: 10000,
      maxIterationTime: 300000, // We really should be making it through the list at least once every 5 minutes
      ...iterateConf,
      name: ownName,
      handler: watchdog => this.provision(watchdog),
      monitor,
    });
    this.iterate.on('error', async () => {
      if (this.stopping) {
        return;
      }
      this.monitor.alert('iteration failed repeatedly, terminating process');
      // give the pool in progress a chance to finish, but don't wait forever if it is hung
      let timer;
      await Promise.race([
        this.terminate().catch(err => this.monitor.reportError(err)),
        new Promise(resolve => (timer = setTimeout(resolve, this.exitTimeout))),
      ]);
      clearTimeout(timer);
      process.exit(1);
    });
  }

  /**
   * Start the Provisioner
   */
  async initiate() {
    await this.providers.forAll(p => p.initiate());
    await this.iterate.start();
  }

  /**
   * Terminate the Provisioner.  Any pool being provisioned is finished (so a
   * cloud create call is never left without its DB write), but no further
   * pools are started.
   */
  async terminate() {
    this.stopping = true;
    // with allowOverlap: false this also waits for a loop that outlived its iteration
    await this.iterate.stop();
    await this.providers.forAll(p => p.terminate());
  }

  /**
   * Run a single provisioning iteration
   *
   * @param {{ touch: () => void }} [watchdog] - lib-iterate watchdog, touched after each pool
   */
  async provision(watchdog) {
    // buffer the estimator's gauges for the whole pass so that pools that are gone drop out
    const snapshot = gaugeSnapshot(this.monitor, PROVISION_GAUGES);
    this.estimator.metric = snapshot.metric;

    // Any once-per-loop work a provider may want to do
    await this.providers.forAll(p => p.prepare());

    await this.#provisionLoop(watchdog);

    // Now allow providers to do whatever per-loop cleanup they may need
    await this.providers.forAll(p => p.cleanup());
    if (!this.stopping) {
      snapshot.publish();
    }
  }

  /**
   * @param {string} workerPoolId
   */
  async #scanWorkersInPool(workerPoolId) {
    const fetch = async (page_size_in, after) =>
      await this.db.fns.get_non_stopped_workers_with_launch_config_scanner_after({
        worker_pool_id_in: workerPoolId,
        worker_group_in: null,
        worker_id_in: null,
        providers_filter_cond_in: null,
        providers_filter_value_in: null,
        page_size_in,
        ...after,
      });

    // errors and launch successes are both counted over the health window
    const recentSince = fromNow(`-${this.healthWindowMinutes} minutes`);
    const stats = new WorkerPoolStats(workerPoolId, {}, { recentSince });
    for await (const row of paginatedIterator({
      fetch,
      indexColumns: ['worker_pool_id', 'worker_group', 'worker_id'],
    })) {
      const worker = Worker.fromDb(row);
      // track the providerIds seen for each worker pool, so they can be removed
      // from the list of previous provider IDs
      stats.providers.add(worker.providerId);
      stats.updateFromWorker(worker);
    }

    // add information about errors in the health window
    const errorsByLc = await this.db.fns.get_worker_pool_error_launch_configs_2(workerPoolId, recentSince, null);
    for (const row of errorsByLc) {
      stats.errorsByLaunchConfig.set(row.launch_config_id, row.count);
    }

    return stats;
  }

  /** @param {{ touch: () => void }} [watchdog] */
  async #provisionLoop(watchdog) {
    // For each worker pool we ask the providers to do stuff
    const workerPools = (await this.db.fns.get_worker_pools_with_launch_configs(null, null)).map(row =>
      WorkerPool.fromDb(row)
    );

    for (const workerPool of workerPools) {
      if (this.stopping) {
        this.monitor.notice('provisioner stopping, skipping remaining worker pools');
        break;
      }
      const elapsedTime = measureTime(1e9);
      const { providerId, previousProviderIds, workerPoolId } = workerPool;

      const provider = this.providers.get(providerId);
      if (!provider) {
        this.monitor.warning(`Worker pool ${workerPool.workerPoolId} has unknown providerId ${workerPool.providerId}`);
        continue;
      } else if (provider.setupFailed) {
        // ignore provisioning for providers that have not been setup correctly
        continue;
      }

      const wpStats = await this.#scanWorkersInPool(workerPoolId); // populate workerPoolsStats

      try {
        await provider.provision({ workerPool, workerPoolStats: wpStats });
      } catch (err) {
        this.monitor.reportError(err, {
          providerId: workerPool.providerId,
          type: 'provisioning-failed',
        }); // Just report this and move on
      }

      await Promise.all(
        previousProviderIds.map(async pId => {
          const provider = this.providers.get(pId);
          if (!provider) {
            this.monitor.info(
              `Worker pool ${workerPool.workerPoolId} has unknown previousProviderIds entry ${pId} (ignoring)`
            );
            return;
          } else if (provider.setupFailed) {
            // if setup failed for this previous provider, then it will remain in the list of previous
            // providers for this pool until it is up and running again, so we can skip this iteration.
            return;
          }

          try {
            await provider.deprovision({ workerPool });
          } catch (err) {
            this.monitor.reportError(err, { providerId: pId }); // Just report this and move on
          }

          // Now if this provider is no longer a provider for any workers that exist
          // in this pool, remove it from the previous providers list
          if (!wpStats.providers.has(pId)) {
            await this.db.fns.remove_worker_pool_previous_provider_id(workerPoolId, pId);
          }
        })
      );

      const duration = elapsedTime();
      this.monitor.log.workerPoolProvisioned({
        workerPoolId: workerPool.workerPoolId,
        providerId: workerPool.providerId,
        duration,
      });
      this.monitor.metric.provisionDuration(duration, {
        workerPoolId: workerPool.workerPoolId,
        providerId: workerPool.providerId,
      });
      watchdog?.touch();
    }
  }
}
