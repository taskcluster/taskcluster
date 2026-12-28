import assert from 'node:assert';
import { randomUUID } from 'node:crypto';
import path from 'node:path';
import { SESv2Client, SendEmailCommand } from '@aws-sdk/client-sesv2';
import { SNSClient, CreateTopicCommand, ListSubscriptionsByTopicCommand, SubscribeCommand } from '@aws-sdk/client-sns';
import {
  SQSClient,
  CreateQueueCommand,
  DeleteMessageCommand,
  GetQueueAttributesCommand,
  ReceiveMessageCommand,
  SetQueueAttributesCommand,
} from '@aws-sdk/client-sqs';
import { mockClient } from 'aws-sdk-client-mock';
import { WebAPIPlatformError } from '@slack/web-api';
import taskcluster from '@taskcluster/client';
import testing from '@taskcluster/lib-testing';
import builder from '../src/api.js';
import mainLoad from '../src/main.js';
import RateLimit from '../src/ratelimit.js';
import debugFactory from 'debug';
const debug = debugFactory('test');
import sinon from 'sinon';

const testclients = {
  'test-client': ['*'],
  'test-server': ['*'],
};

const suiteName = path.basename;
const load = testing.stickyLoader(mainLoad);

const helper = { load, suiteName };
export default helper;

// Set by withServer before the test HTTP server starts.
helper.rootUrl = 'http://127.0.0.1:1';

suiteSetup(async () => {
  load.inject('profile', 'test');
  load.inject('process', 'test');
});

testing.withMonitor(helper);

// set up the testing secrets
helper.secrets = new testing.Secrets({
  secretName: ['project/taskcluster/testing/taskcluster-notify'],
  secrets: {
    aws: [
      { env: 'AWS_ACCESS_KEY_ID', cfg: 'aws.accessKeyId' },
      { env: 'AWS_SECRET_ACCESS_KEY', cfg: 'aws.secretAccessKey' },
    ],
  },
  load: load,
});

/**
 * Define a fake denier that will deny anything with 'denied' in the address
 */
helper.withDenier = skipping => {
  suiteSetup('withDenier', async () => {
    if (skipping()) {
      return;
    }

    load.inject('denier', {
      isDenied: async (_notificationType, notificationAddress) => /denied/.test(notificationAddress),
    });
  });
};

// Every test run shares one SQS queue, so it also has other runs' emails. The
// checkEmails deadline is much shorter than this, so no run still needs an
// email this old.
const STALE_EMAIL_MS = 10 * 60 * 1000;

const emailToken = randomUUID().slice(0, 8);
let emailSeq = 0;
helper.emailAddress = () => `success+${emailToken}-${emailSeq++}@simulator.amazonses.com`;

helper.withSES = (mock, skipping) => {
  let ses;
  let sqs;

  suiteSetup('withSES', async () => {
    if (skipping()) {
      return;
    }

    const cfg = await load('cfg');

    if (mock) {
      ses = mockClient(SESv2Client);
      ses.emails = [];
      ses.on(SendEmailCommand).callsFake(async c => {
        ses.emails.push({
          delivery: { recipients: c.Destination.ToAddresses },
          data: c.Content.Raw.Data.toString(),
        });
        return { MessageId: 'a-message' };
      });
      load.inject('ses', ses);

      helper.checkEmails = address => {
        assert.equal(ses.emails.length, 1, 'Not exactly one email present!');
        assert.deepEqual(ses.emails.pop().delivery.recipients, [address]);
      };
    } else {
      sqs = new SQSClient({
        credentials: {
          accessKeyId: cfg.aws.accessKeyId,
          secretAccessKey: cfg.aws.secretAccessKey,
        },
        region: cfg.aws.region || 'us-east-1',
      });
      const { QueueUrl: emailSQSQueue } = await sqs.send(
        new CreateQueueCommand({
          QueueName: 'taskcluster-notify-test-emails',
        })
      );
      const { Attributes: emailAttr } = await sqs.send(
        new GetQueueAttributesCommand({
          QueueUrl: emailSQSQueue,
          AttributeNames: ['QueueArn'],
        })
      );

      // Send emails to sqs for testing
      const sns = new SNSClient({
        credentials: {
          accessKeyId: cfg.aws.accessKeyId,
          secretAccessKey: cfg.aws.secretAccessKey,
        },
        region: cfg.aws.region || 'us-east-1',
      });
      const { TopicArn: snsArn } = await sns.send(
        new CreateTopicCommand({
          Name: 'taskcluster-notify-test',
        })
      );
      const { Subscriptions: subscriptions } = await sns.send(
        new ListSubscriptionsByTopicCommand({
          TopicArn: snsArn,
        })
      );
      const subscribed = subscriptions.some(subscription => subscription.Endpoint === emailAttr.QueueArn);
      if (!subscribed) {
        await sns.send(
          new SubscribeCommand({
            Protocol: 'sqs',
            TopicArn: snsArn,
            Endpoint: emailAttr.QueueArn,
          })
        );

        // This policy allows the SNS topic subscription to send messages to
        // the SQS queue.  The AWS Console adds a policy automatically when you
        // click "subscribe", and this merely duplicates that policy.
        const Policy = {
          Version: '2012-10-17',
          Statement: [
            {
              Sid: 'Sid1573761323466',
              Effect: 'Allow',
              Principal: { AWS: '*' },
              Action: 'SQS:SendMessage',
              Resource: emailAttr.QueueArn,
              Condition: {
                ArnEquals: {
                  'aws:SourceArn': snsArn,
                },
              },
            },
          ],
        };
        await sqs.send(
          new SetQueueAttributesCommand({
            QueueUrl: emailSQSQueue,
            Attributes: {
              Policy,
            },
          })
        );
      }

      helper.checkEmails = async address => {
        // 25s from now so we dont get past the mocha timeout
        const deadline = Date.now() + 25000;
        let email;
        const ignored = new Set();

        while (!email && Date.now() < deadline) {
          const remaining = Math.floor((deadline - Date.now()) / 1000);
          const resp = await sqs.send(
            new ReceiveMessageCommand({
              QueueUrl: emailSQSQueue,
              MaxNumberOfMessages: 10,
              VisibilityTimeout: 0,
              // Don't let that long poll blow past the deadline
              WaitTimeSeconds: Math.max(1, Math.min(20, remaining)),
            })
          );

          const messages = resp.Messages || [];

          const deleteMessage = message =>
            sqs.send(
              new DeleteMessageCommand({
                QueueUrl: emailSQSQueue,
                ReceiptHandle: message.ReceiptHandle,
              })
            );
          const staleMessages = [];

          for (const message of messages) {
            const notification = JSON.parse(JSON.parse(message.Body).Message);
            if (notification.delivery.recipients.includes(address)) {
              await deleteMessage(message);
              email = notification;
              break;
            }
            debug(`Ignoring email notification for ${notification.delivery.recipients}`);
            ignored.add(message.MessageId);
            if (Date.now() - Date.parse(notification.mail.timestamp) > STALE_EMAIL_MS) {
              staleMessages.push(message);
            }
          }

          // Delete stale emails from other runs, as they would otherwise build up
          // and hide the email we are looking for. This is best effort: another run
          // may be deleting them too, and it shouldn't fail this test.
          await Promise.allSettled(staleMessages.map(deleteMessage));

          if (!email && messages.length > 0) {
            await testing.sleep(1000);
          }
        }

        assert(email, `expected an email delivered to ${address} (saw ${ignored.size} emails to other addresses)`);
      };
    }
  });

  suiteTeardown('withSES', async () => {
    if (skipping()) {
      return;
    }
    if (mock) {
      ses.restore();
    }
  });
};

/**
 * make a queue object with the `task` method stubbed out, and with
 * an `addTask` method to add fake tasks.
 */
const stubbedQueue = () => {
  const tasks = {};
  const queue = new taskcluster.Queue({
    rootUrl: helper.rootUrl,
    credentials: {
      clientId: 'index-server',
      accessToken: 'none',
    },
    fake: {
      task: async taskId => {
        const task = tasks[taskId];
        assert(task, `fake queue has no task ${taskId}`);
        return task;
      },
    },
  });

  queue.addTask = (taskId, task) => {
    tasks[taskId] = task;
  };

  return queue;
};

/**
 * Set up a fake tc-queue object that supports only the `task` method,
 * and inject that into the loader.  This is injected regardless of
 * whether we are mocking.
 *
 * The component is available at `helper.queue`.
 */
helper.withFakeQueue = skipping => {
  suiteSetup('withFakeQueue', () => {
    if (skipping()) {
      return;
    }

    helper.queue = stubbedQueue();
    load.inject('queue', helper.queue);
  });
};

const fakeMatrixSend = () =>
  sinon.fake(roomId => {
    if (roomId.includes('rejected')) {
      const err = new Error('rejected this room');
      err.errcode = 'M_FORBIDDEN';
      throw err;
    }
  });

helper.withFakeMatrix = skipping => {
  suiteSetup('withFakeMatrix', () => {
    if (skipping()) {
      return;
    }

    helper.matrixClient = {
      sendEvent: fakeMatrixSend(),
    };

    load.inject('matrixClient', helper.matrixClient);
  });

  setup(() => {
    helper.matrixClient.sendEvent = fakeMatrixSend();
  });
};

// Mimics the platform errors the Slack client throws when the API answers `ok: false`:
// a channel id of the form `Cerr-<code>` makes the fake fail with that error code
const fakeSlackSend = () =>
  sinon.fake(({ channel }) => {
    if (channel.startsWith('Cerr-')) {
      throw new WebAPIPlatformError({ ok: false, error: channel.slice('Cerr-'.length) });
    }
    return { ok: true };
  });

helper.withFakeSlack = skipping => {
  suiteSetup('withFakeSlack', async () => {
    if (skipping()) {
      return;
    }

    helper.slackClient = {
      chat: {
        postMessage: fakeSlackSend(),
      },
    };

    load.inject('slackClient', helper.slackClient);
  });

  setup(() => {
    helper.slackClient.chat.postMessage = fakeSlackSend();
  });
};

helper.withPulse = skipping => {
  testing.withPulse({ helper, skipping, namespace: 'taskcluster-notify' });
};

/**
 * Set up an API server.
 */
helper.withServer = skipping => {
  let webServer;

  suiteSetup('withServer', async () => {
    if (skipping()) {
      return;
    }
    await load('cfg');

    // Use an ephemeral port so parallel or overlapping test suites do not
    // collide on a fixed port (see taskcluster/taskcluster#3665).
    const port = await testing.getFreePort();
    helper.rootUrl = `http://127.0.0.1:${port}`;
    load.cfg('server.port', port);
    load.cfg('taskcluster.rootUrl', helper.rootUrl);

    // Recreate fakes that were built before the real rootUrl was known.
    if (helper.queue) {
      helper.queue = stubbedQueue();
      load.inject('queue', helper.queue);
    }

    // even if we are using a "real" rootUrl for access to Azure, we use
    // a local rootUrl to test the API, including mocking auth on that
    // rootUrl.
    load.cfg('taskcluster.clientId', null);
    load.cfg('taskcluster.accessToken', null);
    testing.fakeauth.start(testclients, { rootUrl: helper.rootUrl });

    load.inject('rateLimit', new RateLimit({ count: 100, time: 100, noPeriodicPurge: true }));

    helper.NotifyClient = taskcluster.createClient(builder.reference());

    helper.apiClient = new helper.NotifyClient({
      credentials: {
        clientId: 'test-client',
        accessToken: 'doesnt-matter',
      },
      retries: 0,
      rootUrl: helper.rootUrl,
    });

    webServer = await load('server');
  });

  suiteTeardown(async () => {
    if (skipping()) {
      return;
    }
    if (webServer) {
      await webServer.terminate();
      webServer = null;
    }
    testing.fakeauth.stop();
  });
};

helper.withDb = (mock, skipping) => {
  testing.withDb(mock, skipping, helper, 'notify');
};

helper.resetTables = () => {
  setup('reset tables', async () => {
    await testing.resetTables({ tableNames: ['denylisted_notifications'] });
  });
};
