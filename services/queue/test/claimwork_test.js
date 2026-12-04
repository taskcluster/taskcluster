import debugFactory from 'debug';
const debug = debugFactory('test:claim-work');
import assert from 'node:assert';
import slugid from 'slugid';
import taskcluster from '@taskcluster/client';
import { makeRequest } from '@taskcluster/client/src/client.js';
import assume from 'assume';
import helper from './helper.js';
import testing from '@taskcluster/lib-testing';
import { LEVELS } from '@taskcluster/lib-monitor';

helper.secrets.mockSuite(testing.suiteName(), ['aws'], (mock, skipping) => {
  helper.withDb(mock, skipping);
  helper.withAmazonIPRanges(skipping);
  helper.withPulse(skipping);
  helper.withS3(mock, skipping);
  helper.withServer(skipping);
  helper.resetTables();

  // Generate random task queue id to use for this test
  const taskQueueId = helper.makeTaskQueueId('no-provisioner-extended-extended');

  const makeTask = (priority, taskQueueId) => {
    return {
      taskQueueId,
      priority: priority,
      created: taskcluster.fromNowJSON(),
      deadline: taskcluster.fromNowJSON('30 min'),
      payload: {},
      metadata: {
        name: 'Unit testing task',
        description: 'Task created during unit tests',
        owner: 'jonsafj@mozilla.com',
        source: 'https://github.com/taskcluster/taskcluster-queue',
      },
    };
  };

  let monitor;
  suiteSetup(async () => {
    monitor = await helper.load('monitor');
  });

  test('claimWork from empty queue', async () => {
    helper.scopes(
      `queue:claim-work:${taskQueueId}`,
      'queue:worker-id:my-worker-group-extended-extended/my-worker-extended-extended'
    );

    const started = new Date();
    const result = await helper.queue.claimWork(taskQueueId, {
      workerGroup: 'my-worker-group-extended-extended',
      workerId: 'my-worker-extended-extended',
      tasks: 2,
    });
    assert(result.tasks.length === 0, 'Did not expect any claims');
    assert(Date.now() - started >= 20 * 1000, 'Expected 20s sleep');
  });

  test('claimWork from empty queue returns early on server shutdown', async () => {
    helper.scopes(
      `queue:claim-work:${taskQueueId}`,
      'queue:worker-id:my-worker-group-extended-extended/my-worker-extended-extended'
    );

    // swap in a controller we can abort without stopping the server
    const { locals } = (await helper.load('server')).app;
    const original = locals.shutdownController;
    locals.shutdownController = new AbortController();
    try {
      const started = Date.now();
      const url = helper.queue.buildUrl(helper.queue.claimWork, taskQueueId);
      const claim = makeRequest(helper.queue, 'post', url, {
        workerGroup: 'my-worker-group-extended-extended',
        workerId: 'my-worker-extended-extended',
        tasks: 2,
      });
      await testing.sleep(1000);
      locals.shutdownController.abort();

      const response = await claim;
      assert.equal(response.request.options.agent.http.keepAlive, true);
      assert.equal(response.headers.connection, 'close');
      assert.deepEqual(response.body.tasks, []);
      assert(Date.now() - started < 10 * 1000, 'Expected reply well before the 20s timeout');
    } finally {
      locals.shutdownController = original;
    }
  });

  test('claimWork requires scopes', async () => {
    // wrong taskQueueId scope
    helper.scopes(
      `queue:claim-work:${helper.makeTaskQueueId('wrong-provisioner')}`,
      'queue:worker-id:my-worker-group-extended-extended/my-worker-extended-extended'
    );
    await helper.queue
      .claimWork(taskQueueId, {
        workerGroup: 'my-worker-group-extended-extended',
        workerId: 'my-worker-extended-extended',
      })
      .then(
        () => assert(false, 'Expected error'),
        err => assert(err.code, err.code)
      );

    // wrong workerId scope
    helper.scopes(`queue:claim-work:${taskQueueId}`, 'queue:worker-id:my-worker-group/other-worker');
    await helper.queue
      .claimWork(taskQueueId, {
        workerGroup: 'my-worker-group-extended-extended',
        workerId: 'my-worker-extended-extended',
      })
      .then(
        () => assert(false, 'Expected error'),
        err => {
          if (err.code !== 'InsufficientScopes') {
            throw err;
          }
        }
      );
  });

  test('claimWork, reportCompleted', async () => {
    const taskId = slugid.v4();

    debug('### Creating task');
    await helper.queue.createTask(taskId, makeTask('lowest', taskQueueId));
    helper.assertPulseMessage('task-defined');
    helper.assertPulseMessage('task-pending');

    debug('### Claim task');
    // Reduce scopes available to test minimum set of scopes required
    helper.scopes(
      `queue:claim-work:${taskQueueId}`,
      'queue:worker-id:my-worker-group-extended-extended/my-worker-extended-extended',
      `queue:get-task:${taskId}`,
      `queue:status:${taskId}`
    );
    const before = new Date();
    const r1 = await helper.queue.claimWork(taskQueueId, {
      workerGroup: 'my-worker-group-extended-extended',
      workerId: 'my-worker-extended-extended',
    });
    assert.equal(r1.tasks.length, 1, 'Expected a single task');
    assert(r1.tasks[0].status.taskId === taskId, 'Expected specific taskId');
    assert(r1.tasks[0].runId === 0, 'Expected runId = 0');
    const takenUntil = new Date(r1.tasks[0].takenUntil);
    // Compare to time before the request, because claimTimeout is very small
    // so we can only count on takenUntil being larger than or equal to the
    // time before the request was made
    assume(takenUntil.getTime()).is.greaterThan(before.getTime() - 1);

    // check that the task was logged
    assert.deepEqual(
      monitor.manager.messages.find(({ Type }) => Type === 'task-claimed'),
      {
        Type: 'task-claimed',
        Logger: 'taskcluster.test.api',
        Fields: {
          taskQueueId,
          v: 1,
          workerGroup: 'my-worker-group-extended-extended',
          workerId: 'my-worker-extended-extended',
          taskId,
          runId: 0,
        },
        Severity: LEVELS.notice,
      }
    );

    // Check that task definition is included..
    assume(r1.tasks[0].task).deep.equals(await helper.queue.task(taskId));

    debug('### Waiting for task running message');
    helper.assertPulseMessage('task-running');

    debug('### Fetch task status');
    const r2 = helper.checkDates(await helper.queue.status(taskId));
    assume(r2.status).deep.equals(r1.tasks[0].status);

    debug('### reportCompleted');
    // Report completed with temp creds from claimWork
    const queue = new helper.Queue({ rootUrl: helper.rootUrl, credentials: r1.tasks[0].credentials });
    await queue.reportCompleted(taskId, 0);
    helper.assertPulseMessage('task-completed');
  });

  test('claimWork, reclaimTask, reportCompleted', async () => {
    const taskId = slugid.v4();

    debug('### Creating task');
    await helper.queue.createTask(taskId, makeTask('lowest', taskQueueId));
    helper.assertPulseMessage('task-defined');
    helper.assertPulseMessage('task-pending');

    debug('### Claim task');
    // Reduce scopes available to test minimum set of scopes required
    helper.scopes(
      `queue:claim-work:${taskQueueId}`,
      'queue:worker-id:my-worker-group-extended-extended/my-worker-extended-extended',
      `queue:get-task:${taskId}`,
      `queue:status:${taskId}`
    );
    const before = new Date();
    const r1 = await helper.queue.claimWork(taskQueueId, {
      workerGroup: 'my-worker-group-extended-extended',
      workerId: 'my-worker-extended-extended',
    });
    assert.equal(r1.tasks.length, 1, 'Expected a single task');
    assert(r1.tasks[0].status.taskId === taskId, 'Expected specific taskId');
    assert(r1.tasks[0].runId === 0, 'Expected runId = 0');
    const takenUntil = new Date(r1.tasks[0].takenUntil);
    // Compare to time before the request, because claimTimeout is very small
    // so we can only count on takenUntil being larger than or equal to the
    // time before the request was made
    assume(takenUntil.getTime()).is.greaterThan(before.getTime() - 1);

    // Check that task definition is included..
    assume(r1.tasks[0].task).deep.equals(await helper.queue.task(taskId));

    debug('### Waiting for task running message');
    helper.assertPulseMessage('task-running');

    debug('### Fetch task status');
    const r2 = helper.checkDates(await helper.queue.status(taskId));
    assume(r2.status).deep.equals(r1.tasks[0].status);

    debug('### reclaimTask');
    // Use temp creds from claimWork
    let queue = new helper.Queue({ rootUrl: helper.rootUrl, credentials: r1.tasks[0].credentials });
    const r3 = await queue.reclaimTask(taskId, 0);
    const takenUntil2 = new Date(r3.takenUntil);
    assume(takenUntil2.getTime()).is.greaterThan(takenUntil.getTime() - 1);

    // check that the task was logged
    assert.deepEqual(
      monitor.manager.messages.find(({ Type }) => Type === 'task-reclaimed'),
      {
        Type: 'task-reclaimed',
        Logger: 'taskcluster.test.api',
        Fields: {
          workerGroup: 'my-worker-group-extended-extended',
          workerId: 'my-worker-extended-extended',
          taskId,
          runId: 0,
          v: 1,
        },
        Severity: LEVELS.notice,
      }
    );

    debug('### reportCompleted');
    // Report completed with temp creds from reclaimTask
    queue = new helper.Queue({ rootUrl: helper.rootUrl, credentials: r3.credentials });
    await queue.reportCompleted(taskId, 0);
    helper.assertPulseMessage('task-completed');
  });

  test('claimWork gets "high" before "lowest" priority', async () => {
    const taskIdA = slugid.v4();
    const taskIdB = slugid.v4();

    debug('### Creating task');
    await helper.queue.createTask(taskIdB, makeTask('lowest', taskQueueId));
    helper.assertPulseMessage('task-defined', m => m.payload.status.taskId === taskIdB);
    helper.assertPulseMessage('task-pending', m => m.payload.status.taskId === taskIdB);
    helper.clearPulseMessages();

    await helper.queue.createTask(taskIdA, makeTask('high', taskQueueId));
    helper.assertPulseMessage('task-defined', m => m.payload.status.taskId === taskIdA);
    helper.assertPulseMessage('task-pending', m => m.payload.status.taskId === taskIdA);
    helper.clearPulseMessages();

    debug('### ClaimWork');
    const r1 = await helper.queue.claimWork(taskQueueId, {
      workerGroup: 'my-worker-group-extended-extended',
      workerId: 'my-worker-extended-extended',
      tasks: 1,
    });
    assert(r1.tasks.length === 1, 'Expected a task');
    assert(r1.tasks[0].status.taskId === taskIdA, 'Expected high priorty task');
    helper.assertPulseMessage('task-running', m => m.payload.status.taskId === taskIdA);
    helper.assertNoPulseMessage('task-running', m => m.payload.status.taskId === taskIdB);
    helper.clearPulseMessages();

    debug('### ClaimWork');
    const r2 = await helper.queue.claimWork(taskQueueId, {
      workerGroup: 'my-worker-group-extended-extended',
      workerId: 'my-worker-extended-extended',
      tasks: 1,
    });
    assert(r2.tasks.length === 1, 'Expected a task');
    assert(r2.tasks[0].status.taskId === taskIdB, 'Expected high priorty task');
    helper.assertNoPulseMessage('task-running', m => m.payload.status.taskId === taskIdA);
    helper.assertPulseMessage('task-running', m => m.payload.status.taskId === taskIdB);
    helper.clearPulseMessages();

    debug('### reportCompleted');
    // Report completed with temp creds from claimWork
    const queueA = new helper.Queue({ rootUrl: helper.rootUrl, credentials: r1.tasks[0].credentials });
    await queueA.reportCompleted(taskIdA, 0);

    debug('### reportCompleted');
    // Report completed with temp creds from claimWork
    const queueB = new helper.Queue({ rootUrl: helper.rootUrl, credentials: r2.tasks[0].credentials });
    await queueB.reportCompleted(taskIdB, 0);
  });

  test('createTask twice, claimWork, reportCompleted', async () => {
    const taskQueueId = helper.makeTaskQueueId('no-provisioner-extended-extended');
    const taskId = slugid.v4();
    const task = makeTask('lowest', taskQueueId);

    debug('### Creating task');
    await helper.queue.createTask(taskId, task);
    helper.assertPulseMessage('task-defined', m => m.payload.status.taskId === taskId);
    helper.assertPulseMessage('task-pending', m => m.payload.status.taskId === taskId);
    helper.clearPulseMessages();

    debug('### Creating task (again)');
    await helper.queue.createTask(taskId, task);
    helper.assertPulseMessage('task-defined', m => m.payload.status.taskId === taskId);
    helper.assertPulseMessage('task-pending', m => m.payload.status.taskId === taskId);
    helper.clearPulseMessages();

    debug('### Claim task');
    const r1 = await helper.queue.claimWork(taskQueueId, {
      workerGroup: 'my-worker-group-extended-extended',
      workerId: 'my-worker-extended-extended',
      tasks: 2,
    });
    assert.equal(r1.tasks.length, 1, 'Expected a single task');
    assert(r1.tasks[0].status.taskId === taskId, 'Expected specific taskId');
    assert(r1.tasks[0].runId === 0, 'Expected runId = 0');

    debug('### reportCompleted');
    // Report completed with temp creds from claimWork
    const queue = new helper.Queue({ rootUrl: helper.rootUrl, credentials: r1.tasks[0].credentials });
    await queue.reportCompleted(taskId, 0);
  });
});
