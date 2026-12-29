import { Client, connectionStringCredentials, Connection } from '../src/index.js';
import amqplib from 'amqplib';
import assume from 'assume';
import debugModule from 'debug';
import slugid from 'slugid';
import helper from './helper.js';
import { suiteName } from '@taskcluster/lib-testing';

helper.secrets.mockSuite(suiteName(), ['pulse'], (mock, skipping) => {
  if (mock) {
    return; // Only test with real creds
  }
  let connectionString, credentials;

  // use a unique name for each test run, just to ensure nothing interferes
  const unique = Date.now().toString();
  const exchangeName = `exchanges/test/${unique}`;
  const queueName = `queues/test/${unique}`;
  const routingKey = 'greetings';
  const message = Buffer.from('Hello');
  const debug = debugModule('test');
  const monitor = helper.monitor;

  setup(async () => {
    connectionString = helper.secrets.get('pulse').connectionString;
    credentials = connectionStringCredentials(connectionString);
  });

  // publish a message to the exchange using just amqplib, declaring the
  // exchange in the process
  const publishMessage = async () => {
    const conn = await amqplib.connect(connectionString);
    const chan = await conn.createConfirmChannel();
    await chan.assertExchange(exchangeName, 'topic');
    // declare and bind the queue, too, so that the message waits there for
    // the consumer
    await chan.assertQueue(queueName);
    await chan.bindQueue(queueName, exchangeName, '#');

    // the broker silently drops unroutable messages unless they are mandatory;
    // it returns those before confirming them
    let returned = false;
    chan.on('return', () => {
      returned = true;
    });

    debug('publishing fake message to exchange %s', exchangeName);
    await chan.publish(exchangeName, routingKey, message, { mandatory: true });
    await chan.waitForConfirms();
    await chan.close();
    await conn.close();
    if (returned) {
      throw new Error('message was not routed to the queue');
    }
    debug('publish complete');
  };

  test('start and immediately stop', async () => {
    let gotConnection = false;
    const client = new Client({
      credentials,
      retirementDelay: 50,
      minReconnectionInterval: 20,
      monitor,
      namespace: 'guest',
    });
    client.on('connected', () => {
      gotConnection = true;
    });
    await client.stop();
    assume(gotConnection).to.equal(false);
  });

  test('activeConnection', async () => {
    const client = new Client({
      credentials,
      retirementDelay: 50,
      minReconnectionInterval: 20,
      monitor,
      namespace: 'guest',
    });
    assume(client.activeConnection).to.equal(undefined);
    await new Promise((resolve, reject) => {
      client.on('connected', conn => {
        try {
          assume(client.activeConnection).to.equal(conn);
        } catch (err) {
          return reject(err);
        }
        resolve();
      });
    });
    await client.stop();
    assume(client.activeConnection).to.equal(undefined);
  });

  test('recycle interval', async () => {
    let recycles = 0;
    const client = new Client({
      credentials,
      recycleInterval: 5,
      retirementDelay: 50,
      monitor,
      namespace: 'guest',
    });

    // simplify _startConnection to the important part for this test:
    // updating the timer (and counting calls)
    client._startConnection = () => {
      recycles++;
      return new Connection(50);
    };

    await new Promise(resolve => setTimeout(resolve, 200));
    await client.stop();
    assume(recycles).is.gt(5);
  });

  test('minReconnectionInterval', async () => {
    let connections = 0;
    const oldConnect = amqplib.connect;
    amqplib.connect = async () => {
      connections++;
      throw new Error('uhoh');
    };

    const client = new Client({
      credentials,
      retirementDelay: 50,
      minReconnectionInterval: 10,
      monitor,
      namespace: 'guest',
    });

    try {
      // Run the Client for 100ms.  At 10ms per connection, wes should get about 10
      // connections; if the minReconnectionInterval doesn't work, we'll get a lot
      // more than that!
      await new Promise(resolve => setTimeout(resolve, 100));
      await client.stop();
    } finally {
      amqplib.connect = oldConnect;
    }
    assume(connections).is.between(5, 15);
  });

  test('start and stop after connection is established', async () => {
    const client = new Client({
      credentials,
      retirementDelay: 50,
      minReconnectionInterval: 20,
      monitor,
      namespace: 'guest',
    });

    await new Promise((resolve, reject) => {
      client.onConnected(() => {
        client.stop().then(resolve, reject);
      });
    });
  });

  test('start, fail, and then stop', async () => {
    const client = new Client({
      credentials,
      retirementDelay: 50,
      minReconnectionInterval: 20,
      monitor,
      namespace: 'guest',
    });

    await new Promise((resolve, reject) => {
      client.once('connected', connection => {
        connection.failed();
        client.once('connected', () => {
          client.stop().then(resolve, reject);
        });
      });
    });
  });

  test('withConnection', async () => {
    const client = new Client({
      credentials,
      retirementDelay: 50,
      minReconnectionInterval: 20,
      monitor,
      namespace: 'guest',
    });

    let gotConnection = false;
    let finishedWithConnection = false;
    client
      .withConnection(() => {
        gotConnection = true;
      })
      .then(() => {
        finishedWithConnection = true;
      });

    assume(finishedWithConnection).to.equal(false);
    await new Promise((resolve, reject) => {
      client.once('connected', () => {
        client.stop().then(resolve, reject);
      });
    });

    // check that the withConnection function was called, and that its
    // promise is resolved.
    assume([gotConnection, finishedWithConnection]).to.eqls([true, true]);
  });

  suite('withChannel', () => {
    let client;

    setup(() => {
      if (skipping()) {
        return;
      }

      client = new Client({
        credentials,
        retirementDelay: 50,
        minReconnectionInterval: 20,
        monitor,
        namespace: 'guest',
      });
    });

    teardown(async () => {
      if (skipping()) {
        return;
      }

      await client.stop();
    });

    test('asserting a queue', async () => {
      const queueName = client.fullObjectName('queue', slugid.v4());

      await client.withChannel(async chan => {
        await chan.assertQueue(queueName);
      });

      let queueInfo;
      await client.withChannel(async chan => {
        queueInfo = await chan.checkQueue(queueName);
        await chan.deleteQueue(queueName);
      });

      assume(queueInfo.queue).to.equal(queueName);
    });

    test('with an error', async () => {
      const queueName = client.fullObjectName('queue', slugid.v4());

      let gotException;
      try {
        await client.withChannel(async () => {
          // throw an error to exercise error-handling code
          throw new Error('uhoh');
        });
      } catch (err) {
        if (/uhoh/.test(err)) {
          // note that we can't tell if the channel was closed properly
          gotException = true;
        } else {
          throw err;
        }
      }
      assume(gotException).to.equal(true);

      // clean up..
      await client.withChannel(async chan => {
        await chan.deleteQueue(queueName);
      });

      // check that it did not kill the connection
      assume(client.connections.length).to.equal(1);
    });

    test('binding nonexistent exchange', async () => {
      const queueName = client.fullObjectName('queue', slugid.v4());

      await client.withChannel(async chan => {
        await chan.assertQueue(queueName);
      });

      let err;
      try {
        await client.withChannel(async chan => {
          await chan.bindQueue(queueName, 'nosuchexchange', '#');
        });
      } catch (e) {
        err = e;
      }
      assume(err.code).to.equal(404);

      // clean up..
      await client.withChannel(async chan => {
        await chan.deleteQueue(queueName);
      });

      // check that it did not kill the connection
      assume(client.connections.length).to.equal(1);
    });
  });

  test('consumer (with failures)', async () => {
    // Publish before the client starts. If both create the same binding at
    // once, RabbitMQ can confirm the second bind before the route is live, and
    // then drops the message.
    await publishMessage();

    const client = new Client({
      credentials,
      retirementDelay: 50,
      minReconnectionInterval: 20,
      monitor,
      namespace: 'guest',
    });

    const fakeFailure = new Error('uhoh');
    let failureCount = 0;
    let messageReceived = 0;

    try {
      await new Promise((resolve, reject) => {
        client.on('connected', async conn => {
          let chan, consumer;

          // do the per-connection setup we expect a user to do
          try {
            const amqp = conn.amqp;
            chan = await amqp.createChannel();
            chan.on('error', reject);
            await chan.assertExchange(exchangeName, 'topic');
            await chan.assertQueue(queueName);
            await chan.bindQueue(queueName, exchangeName, '#');

            // simulate a failure..
            if (++failureCount < 3) {
              debug('fake failure number %s', failureCount);
              throw fakeFailure;
            }

            consumer = await chan.consume(queueName, msg => {
              try {
                assume(msg.content).to.deeply.equal(message);
                messageReceived++;
                chan.ack(msg);
              } catch (err) {
                return reject(err);
              }
              resolve();
            });

            conn.on('retiring', () => {
              chan.cancel(consumer.consumerTag).catch(reject);
            });
          } catch (err) {
            debug('error in connected listener: %s', err);
            if (err !== fakeFailure) {
              return reject(err);
            }
            conn.failed();
          }
        });
      });

      assume(messageReceived).to.equal(1);
      assume(failureCount).to.equal(3);
    } finally {
      await client.stop();
    }
  });
});
