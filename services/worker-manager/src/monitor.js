import { MonitorManager } from '@taskcluster/lib-monitor';

MonitorManager.register({
  name: 'workerPoolProvisioned',
  title: 'Worker Pool Provisioned',
  type: 'worker-pool-provisioned',
  version: 2,
  level: 'info',
  description: "A worker pool's provisioning run has completed",
  fields: {
    workerPoolId: 'The worker pool ID',
    providerId: 'The provider that did the work for this worker pool.',
    duration: 'Time taken to provision the worker pool in ms',
  },
});

MonitorManager.register({
  name: 'workerRequested',
  title: 'Worker Requested',
  type: 'worker-requested',
  version: 1,
  level: 'notice',
  description: 'A worker has been requested from a cloud api',
  fields: {
    workerPoolId: 'The worker pool ID',
    providerId: 'The provider that did the work for this worker pool.',
    workerGroup: 'The worker group for this worker',
    workerId: 'The worker that was created',
    terminateAfter: 'Time after which worker should be terminated',
  },
});

MonitorManager.register({
  name: 'workerRunning',
  title: 'Worker Running',
  type: 'worker-running',
  version: 2,
  level: 'notice',
  description: 'A worker has been marked as running',
  fields: {
    workerPoolId: 'The worker pool ID',
    providerId: 'The provider that did the work for this worker pool.',
    workerId: 'The worker that is running',
    registrationDuration: 'Time in seconds from worker creation to registration',
  },
});

MonitorManager.register({
  name: 'workerStopped',
  title: 'Worker Stopped',
  type: 'worker-stopped',
  version: 4,
  level: 'notice',
  description: 'A worker has been marked as stopped',
  fields: {
    workerPoolId: 'The worker pool ID',
    providerId: 'The provider that did the work for this worker pool.',
    workerId: 'The worker that was stopped',
    reason: 'The reason this worker is considered stopped, when the provider can tell',
    workerAge: 'Total time in seconds since worker was created',
    runningDuration:
      'Time in seconds from worker registration to removal request, or to stop when no removal was observed (null if never registered)',
    deprovisionDuration: 'Time in seconds from removal request to worker stopped (null if no removal was observed)',
  },
});

MonitorManager.register({
  name: 'workerRemoved',
  title: 'Worker Removed',
  type: 'worker-removed',
  version: 2,
  level: 'notice',
  description: `
    A request has been made to stop a worker.  This operation can sometimes
    take some time.
  `,
  fields: {
    workerPoolId: 'The worker pool ID',
    providerId: 'The provider that did the work for this worker pool.',
    workerId: 'The worker that is being removed',
    reason: 'The reason this worker is being removed',
    workerAge: 'Total time in seconds since worker was created',
    runningDuration:
      'Time in seconds from worker registration to removal request, or to stop when no removal was observed (null if never registered)',
  },
});

MonitorManager.register({
  name: 'simpleEstimate',
  title: 'Simple Estimate Provided',
  type: 'simple-estimate',
  version: 4,
  level: 'any',
  description: 'The simple estimator has decided that we need some number of instances.',
  fields: {
    workerPoolId: 'The worker pool name',
    pendingTasks: 'The number of tasks the queue reports are pending for this worker pool',
    minCapacity: 'The minimum amount of capacity that should be running',
    maxCapacity: 'The maximum amount of capacity that should be running',
    scalingRatio: 'The ratio of workers to spawn per pending task for this worker pool.',
    existingCapacity: 'Amount of currently requested and available capacity',
    desiredCapacity: 'Amount of capacity that this estimator thinks we should have',
    requestedCapacity: 'Amount of capacity that this estimator thinks we should add',
    stoppingCapacity: 'Amount of capacity being stopped',
  },
});

MonitorManager.register({
  name: 'scanSeen',
  title: 'Scan Seen',
  type: 'scan-seen',
  version: 3,
  level: 'notice',
  description: 'The results of a worker-scanner run',
  fields: {
    providerId: 'The provider that has completed this scan',
    seen: 'A map of workerPoolId that were seen to how much capacity was seen',
    total: 'Total number of workers seen',
  },
});

MonitorManager.register({
  name: 'workerError',
  type: 'worker-error',
  title: 'Worker Error',
  level: 'notice',
  version: 1,
  description: `
    An error was reported regarding the given worker pool.  Such errors are generally
    the responsibility of the owner of the worker pool, but may also indicate issues
    with the Taskcluster deployment and as such are reported in the service logs as
    well.  Note that the 'extra' data associated with such a report is not included
    here.  To see that, use the UI or API to view the worker pool errors directly.`,
  fields: {
    workerPoolId: 'The workerPool where the error occurred',
    errorId: 'The unique id of this error report',
    kind: 'The error kind',
    title: 'The error title',
    description: 'Description of the error',
  },
});

MonitorManager.register({
  name: 'cloudApiPaused',
  title: 'Cloud API Paused',
  type: 'cloud-api-paused',
  version: 1,
  level: 'any',
  description: 'Rate limiting engaged for a cloud api',
  fields: {
    providerId: 'Which provider has hit a limit',
    queueName: 'Which queue is paused -- there is one for each class of api request',
    reason: 'Either `errors` or `rateLimit`.',
    queueSize: 'Number of requests remaining in the queue when it is paused.',
    duration: 'Length of time the queue is paused for in ms.',
  },
});

MonitorManager.register({
  name: 'cloudApiResumed',
  title: 'Cloud API Resumed',
  type: 'cloud-api-resumed',
  version: 1,
  level: 'notice',
  description: 'A provider has resumed api requests.',
  fields: {
    providerId: 'Which provider has hit a limit (each provider manages a single project)',
    queueName: 'Which queue is paused -- there is one for each class of api request',
  },
});

MonitorManager.register({
  name: 'cloudApiMetrics',
  title: 'Cloud API call metrics',
  type: 'cloud-api-metrics',
  version: 1,
  level: 'notice',
  description: 'Metrics for cloud api calls',
  fields: {
    providerId: 'Metrics for the given provider',
    total: 'Total number of API calls made',
    success: 'Number of successful API calls',
    failed: 'Number of failed API calls',
    retries: 'Number of retried API calls',
    byStatus: 'Map of HTTP status codes to counts',
    min: 'Minimum API call duration in milliseconds',
    max: 'Maximum API call duration in milliseconds',
    avg: 'Average API call duration in milliseconds',
    median: 'Median API call duration in milliseconds',
    p95: '95th percentile API call duration in milliseconds',
    p99: '99th percentile API call duration in milliseconds',
  },
});

MonitorManager.register({
  name: 'registrationErrorWarning',
  title: 'Registration Error Warning',
  type: 'registration-error-warning',
  version: 1,
  level: 'warning',
  description: `
    Something has tried to register as a worker but failed. This could indicate either a bug
    or that somebody is trying to impersonate a worker.
  `,
  fields: {
    message: 'Description of this error from the taskcluster side',
    error: 'Error message from cloud that triggered this',
    workerPoolId: 'The worker pool ID',
    providerId: 'The provider that did the work for this worker pool.',
    workerId: 'The worker that failed',
  },
});

MonitorManager.register({
  name: 'registrationNewIntermediateCertificate',
  title: 'Registration of New Intermediate Certificate',
  type: 'registration-new-intermediate-certificate',
  version: 1,
  level: 'warning',
  description: `
    A worker's identify proof message was signed by an unknown intermediate certificate.
    This was successfully downloaded, verified by root CAs, and added to the CA store.
  `,
  fields: {
    subject: 'The distinguished name of the certificate subject',
    issuer: 'The distinguished name of the certificate issuer',
    fingerprint: 'The fingerprint of the certificate',
    url: 'The URL from which the certificate was downloaded',
  },
});

MonitorManager.register({
  name: 'registrationRejectedIntermediateCertificateUrl',
  title: 'Registration Rejected Intermediate Certificate URL',
  type: 'registration-rejected-intermediate-certificate-url',
  version: 1,
  level: 'warning',
  description: `
    A worker registration attempted to download an intermediate certificate from
    a URL that is outside the configured AIA allowlist.
  `,
  fields: {
    url: 'The rejected intermediate certificate URL',
    workerPoolId: 'The worker pool ID',
    providerId: 'The provider that did the work for this worker pool.',
    workerId: 'The worker that failed',
  },
});

MonitorManager.register({
  name: 'launchConfigSelectorsDebug',
  title: 'Launch Config Selector Debug Information',
  type: 'launch-config-selector-debug',
  version: 1,
  level: 'debug',
  description: `
    During worker pool provisioning, launch config selector may change config weight
    based on current state of the system and initial data.
    This event may help to understand how launch configs were used at selection time
    and what their adjusted weights were.
  `,
  fields: {
    workerPoolId: 'Worker Pool ID',
    weights: 'An object with launchConfigId as a key and adjusted weight as value',
    remainingCapacity: 'An object with launchConfigId as a key and remaining capacity',
  },
});

MonitorManager.register({
  name: 'azureResourceGroupEnsured',
  title: 'Azure Resource Group Create or Update Information',
  type: 'azure-resource-group-ensure',
  version: 1,
  level: 'notice',
  description: `
    When ARM template is being deployed with custom resource group name,
    Azure provider would create or update the resource group.
    This is to make sure that deployment is run in the existing resource group.
  `,
  fields: {
    workerPoolId: 'Worker Pool ID',
    resourceGroupName: 'Resource Group Name',
    location: 'Location',
  },
});

MonitorManager.register({
  name: 'azureInstanceViewRepeated404',
  title: 'Azure InstanceView Repeated 404',
  type: 'azure-instance-view-repeated-404',
  version: 1,
  level: 'warning',
  description: `
    Azure VM instanceView returned 404 repeatedly for the same worker.
    Worker Manager treats this as missing to avoid getting stuck in a transient loop.
  `,
  fields: {
    providerId: 'Provider ID',
    workerPoolId: 'Worker Pool ID',
    workerGroup: 'Worker Group',
    workerId: 'Worker ID',
    vmName: 'Azure VM name',
    provisioningState: 'Provisioning state returned by virtualMachines.get',
    instanceView404Streak: 'Consecutive count of instanceView 404 responses',
  },
});

MonitorManager.register({
  name: 'azureThrottled',
  title: 'Azure API Throttled (429)',
  type: 'azure-throttled',
  version: 1,
  level: 'warning',
  description: `
    Azure ARM API returned HTTP 429 (Too Many Requests).
    Includes rate-limit headers from the throttled response for diagnosing
    which subscription limits are being hit.
  `,
  fields: {
    providerId: 'Provider ID',
    operationType: 'HTTP operation category: read, write, or delete',
    retryAfterSeconds: 'Retry-After header value in seconds, or null if absent',
    remainingReads: 'x-ms-ratelimit-remaining-subscription-reads value, or null',
    remainingWrites: 'x-ms-ratelimit-remaining-subscription-writes value, or null',
    remainingDeletes: 'x-ms-ratelimit-remaining-subscription-deletes value, or null',
    remainingResource: 'x-ms-ratelimit-remaining-resource raw value, or null',
  },
});

MonitorManager.register({
  name: 'azureTeardownMode',
  title: 'Azure Worker Teardown Mode',
  type: 'azure-teardown-mode',
  version: 1,
  level: 'info',
  description: `
    Records how an Azure worker's resources were torn down: 'fast' when the VM's
    NIC/IP/disks cascade-delete with the VM (so the per-resource GET/delete walk
    is skipped), or 'slow' for the resource-by-resource walk. Lets us measure the
    API-call reduction and confirm the fast path engages on cascading ARM pools.
  `,
  fields: {
    providerId: 'Provider ID',
    workerPoolId: 'Worker Pool ID',
    launchConfigId: 'Launch Config ID',
    workerId: 'Worker ID',
    mode: "Teardown mode: 'fast' (cascade short-circuit) or 'slow' (full walk)",
  },
});

MonitorManager.register({
  name: 'danglingResource',
  title: 'Dangling Cloud Resource',
  type: 'dangling-resource',
  version: 1,
  level: 'notice',
  description: `
    A cloud resource tagged as managed by taskcluster that worker-manager no
    longer tracks, found by the periodic dangling-resources check.  No action is
    taken on it.  Reason is one of: 'untracked' (instance with no worker row),
    'stopped-but-alive' (instance whose worker is STOPPED), 'unattached' (disk,
    NIC or IP not attached to anything).
  `,
  fields: {
    providerId: 'Provider ID',
    providerType: 'Provider type (google, aws, azure)',
    resourceType: "Resource type: 'instance', 'disk', 'nic' or 'ip'",
    resourceId: 'Cloud resource ID',
    name: 'Cloud resource name',
    location: 'Zone, region or location of the resource',
    reason: "Why the resource is considered dangling: 'untracked', 'stopped-but-alive' or 'unattached'",
    legacy: 'True if the resource has no root-url tag, so it may belong to another deployment',
    workerPoolId: 'Worker pool ID from the resource tags, or null',
    workerGroup: 'Worker group of the matching worker key, or null',
    workerId: 'Worker ID of the matching worker key, or null',
    workerState: 'State of the matching worker row, or null if there is none',
    createdAt: 'Resource creation time',
    ageHours: 'Resource age in hours',
  },
});

MonitorManager.register({
  name: 'danglingResourcesSummary',
  title: 'Dangling Cloud Resources Summary',
  type: 'dangling-resources-summary',
  version: 1,
  level: 'notice',
  description: `
    Per-provider summary of a dangling-resources check run: how many resources
    tagged as managed by taskcluster were listed, how many were excluded, and how
    many were found dangling, by reason.  Providers sharing a cloud account
    (same GCP project, Azure subscription or AWS access key) are listed once,
    and their summary is logged under the first of them.
  `,
  fields: {
    providerId: 'Provider ID',
    providerType: 'Provider type (google, aws, azure)',
    listed: 'Total resources listed with the managed-by taskcluster tag',
    byType: 'Listed resources by resource type',
    foreign: "Resources tagged with another deployment's root URL (not checked)",
    legacy: 'Resources without a root-url tag (checked, but may belong to another deployment)',
    tooYoung: 'Resources younger than the grace period (not checked)',
    unknownAge: 'Resources with no known creation time (not checked)',
    dangling: 'Dangling resources by reason',
    listErrors: '1 if listing resources failed (nothing was checked), else 0',
    lookupErrors: 'Number of worker lookups that failed',
  },
});

const commonLabels = {
  workerPoolId: 'The worker pool ID',
  providerId: 'ID of the provider',
};
const labelsWithWorkerGroup = {
  ...commonLabels,
  workerGroup: 'Worker group (region/zone/location)',
};

MonitorManager.registerMetric('existingCapacity', {
  name: 'worker_manager_existing_capacity',
  type: 'gauge',
  title: 'Existing capacity',
  description: `
    This number represents the running capacity of running and not quarantined workers.
  `,
  labels: labelsWithWorkerGroup,
  registers: ['provision'],
});

MonitorManager.registerMetric('stoppingCapacity', {
  name: 'worker_manager_stopping_capacity',
  type: 'gauge',
  title: 'Stopping capacity',
  description: `
    This number represents the running capacity of workers that are stopping.
  `,
  labels: labelsWithWorkerGroup,
  registers: ['provision'],
});

MonitorManager.registerMetric('requestedCapacity', {
  name: 'worker_manager_requested_capacity',
  type: 'gauge',
  title: 'Requested capacity',
  description: `
    This number represents the running capacity of workers that are requested.
  `,
  labels: labelsWithWorkerGroup,
  registers: ['provision'],
});

MonitorManager.registerMetric('desiredCapacity', {
  name: 'worker_manager_desired_capacity',
  type: 'gauge',
  title: 'Desired capacity',
  description: `
    This number represents calculation of the estimator for a given worker pool,
    with regards to min and max capacity of the worker pool, number of adjusted
    pending tasks and scaling ratio. Refer to estimator.js for exact logic.
  `,
  labels: commonLabels,
  registers: ['provision'],
});

MonitorManager.registerMetric('totalIdleCapacity', {
  name: 'worker_manager_total_idle_capacity',
  type: 'gauge',
  title: 'Total idle capacity',
  description: `
    This number represents difference in existing capacity
    (running capacity of running and not quarantined workers), and the number of
    claimed tasks.
  `,
  labels: commonLabels,
  registers: ['provision'],
});

MonitorManager.registerMetric('adjustedPendingTasks', {
  name: 'worker_manager_adjusted_pending_tasks',
  type: 'gauge',
  title: 'Adjusted pending tasks',
  description: `
    This number represents difference in pending tasks and idle capacity.
    Adjustment is needed to make sure workers that are still running and are currently
    not doing any work, will soon pick up those tasks, so we don't need additional workers for those.
    Assumption is that those idling workers would pick up tasks soon.
  `,
  labels: commonLabels,
  registers: ['provision'],
});

MonitorManager.registerMetric('pendingTasks', {
  name: 'worker_manager_pending_tasks',
  type: 'gauge',
  title: 'Pending tasks',
  description: `
    This number represents the number of pending tasks.
  `,
  labels: commonLabels,
  registers: ['provision'],
});

MonitorManager.registerMetric('claimedTasks', {
  name: 'worker_manager_claimed_tasks',
  type: 'gauge',
  title: 'Claimed tasks',
  description: `
    This number represents the number of claimed tasks.
  `,
  labels: commonLabels,
  registers: ['provision'],
});

MonitorManager.registerMetric('provisionDuration', {
  name: 'worker_manager_worker_pool_provision_seconds',
  type: 'histogram',
  title: 'Worker pool provision duration',
  description: 'Time it took to provision a single worker pool',
  labels: commonLabels,
  registers: ['provision'],
  buckets: [0.01, 0.05, 0.1, 0.5, 1, 5, 10],
});

MonitorManager.registerMetric('workerRegistrationDuration', {
  name: 'worker_manager_worker_registration_seconds',
  type: 'histogram',
  title: 'Worker registration duration',
  description: `
    Time for a worker to go from being requested to successfully registering
    with worker-manager
  `,
  labels: commonLabels,
  registers: ['default', 'provision', 'scan'],
  buckets: [15, 30, 45, 60, 90, 120, 180, 300, 600, 1200, 1800],
});

MonitorManager.registerMetric('workerProvisionDuration', {
  name: 'worker_manager_worker_provision_seconds',
  type: 'histogram',
  title: 'Worker provision duration',
  description: `
    Time from when a worker was requested to when the system booted,
    measuring cloud VM provisioning time. Only recorded when the worker
    provides systemBootTime in its registration request.
  `,
  labels: labelsWithWorkerGroup,
  registers: ['default', 'provision'],
  buckets: [15, 30, 45, 60, 90, 120, 180, 300, 600, 1200, 1800],
});

MonitorManager.registerMetric('workerStartupDuration', {
  name: 'worker_manager_worker_startup_seconds',
  type: 'histogram',
  title: 'Worker startup duration',
  description: `
    Time from when the system booted to when the worker registered with
    worker-manager, measuring worker startup time. Only recorded when
    the worker provides systemBootTime in its registration request.
  `,
  labels: labelsWithWorkerGroup,
  registers: ['default', 'provision'],
  buckets: [5, 10, 15, 30, 45, 60, 90, 120, 180, 300, 600],
});

MonitorManager.registerMetric('workerLifetime', {
  name: 'worker_manager_worker_lifetime_seconds',
  type: 'histogram',
  title: 'Worker lifetime',
  description: `
    Time for a worker to go from running to either being removed or fully
    stopped
  `,
  labels: commonLabels,
  registers: ['default', 'provision', 'scan'],
  buckets: [60, 300, 900, 1800, 3600, 7200, 14400, 28800, 86400, 172800, 604800, 1209600],
});

MonitorManager.registerMetric('workerRegistrationFailure', {
  name: 'worker_manager_worker_registration_failures_total',
  type: 'counter',
  title: 'Workers that never registered',
  description: `
    Counts workers that were requested but never registered before being
    removed or stopped.
  `,
  labels: commonLabels,
  registers: ['default', 'provision', 'scan'],
});

MonitorManager.registerMetric('scanSeen', {
  name: 'worker_manager_worker_pool_scan_seen_workers',
  type: 'gauge',
  title: 'Worker pool workers checked during scan',
  description: 'Total number of workers checked for given workerPoolId during scanning.',
  labels: commonLabels,
  registers: ['scan'],
});

MonitorManager.registerMetric('scanErrors', {
  name: 'worker_manager_worker_pool_scan_errors',
  type: 'gauge',
  title: 'Worker pool errors during scan',
  description: 'Total number of errors for worker pool during scanning',
  labels: commonLabels,
  registers: ['scan'],
});

MonitorManager.registerMetric('workersToTerminate', {
  name: 'worker_manager_workers_to_terminate',
  type: 'gauge',
  title: 'Workers marked for termination',
  description: 'Number of workers marked for termination per worker pool during scanning, labeled by reason.',
  labels: {
    ...commonLabels,
    reason: 'Reason for termination (over_capacity, launch_config_archived)',
  },
  registers: ['scan'],
});

MonitorManager.registerMetric('azureThrottleCount', {
  name: 'worker_manager_azure_throttle_total',
  type: 'counter',
  title: 'Azure API throttle events',
  description: 'Count of HTTP 429 responses from Azure ARM API',
  labels: {
    providerId: 'ID of the provider',
    operationType: 'HTTP operation category: read, write, or delete',
  },
  registers: ['provision', 'scan'],
});

MonitorManager.registerMetric('azureTeardownCount', {
  name: 'worker_manager_azure_teardown_total',
  type: 'counter',
  title: 'Azure worker teardowns',
  description:
    "Count of Azure worker teardowns by mode: 'fast' (cascade short-circuit) vs 'slow' (per-resource walk), per worker pool",
  labels: {
    providerId: 'ID of the provider',
    workerPoolId: 'The worker pool ID',
    mode: "Teardown mode: 'fast' or 'slow'",
  },
  registers: ['scan'],
});

MonitorManager.registerMetric('azureArmDeploymentError', {
  name: 'worker_manager_azure_arm_deployment_errors_total',
  type: 'counter',
  title: 'Azure ARM deployment errors',
  description:
    'Count of Azure ARM deployment creation failures and failed deployment operations by worker pool, location, and Azure error details',
  labels: {
    providerId: 'ID of the provider',
    workerPoolId: 'The worker pool ID',
    workerGroup: 'Worker group (region/zone/location)',
    errorKind: 'Worker-manager error kind',
    errorCode: 'Azure error code',
    statusCode: 'Operation status code from the resource provider',
    provisioningState: 'Azure provisioning state',
    provisioningOperation: 'Azure provisioning operation',
    targetResourceType: 'Azure target resource type',
    vmSize: 'Azure VM size',
    priority: 'Azure VM priority',
  },
  registers: ['provision', 'scan'],
});

MonitorManager.registerMetric('azureRateLimitRemaining', {
  name: 'worker_manager_azure_ratelimit_remaining',
  type: 'gauge',
  title: 'Azure rate limit remaining quota',
  description: 'Most recently observed value of Azure x-ms-ratelimit-remaining-subscription-* headers',
  labels: {
    providerId: 'ID of the provider',
    limitType: 'Rate limit category: reads, writes, or deletes',
  },
  registers: ['provision', 'scan'],
});
