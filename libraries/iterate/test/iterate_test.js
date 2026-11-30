import subject from '../src/index.js';
import assume from 'assume';
import debugFactory from 'debug';
const debug = debugFactory('iterate-test');
import { MonitorManager } from '@taskcluster/lib-monitor';
import testing from '@taskcluster/lib-testing';

const possibleEvents = [
  'started',
  'stopped',
  'completed',
  'iteration-start',
  'iteration-success',
  'iteration-failure',
  'iteration-complete',
  'error',
];

class IterateEvents {
  constructor(iterator, expectedOrder) {
    this.iterator = iterator;
    this.expectedOrder = expectedOrder;
    this.orderOfEmission = [];
    for (const x of possibleEvents) {
      iterator.on(x, () => {
        this.orderOfEmission.push(x);
      });
    }
  }

  assert() {
    const dl = () => {
      // dl === dump list
      return (
        `\nExpected: ${JSON.stringify(this.expectedOrder, null, 2)}` +
        `\nActual: ${JSON.stringify(this.orderOfEmission, null, 2)}`
      );
    };

    if (this.orderOfEmission.length !== this.expectedOrder.length) {
      throw new Error(`order emitted differs in length from expectation ${dl()}`);
    }

    for (let i = 0; i < this.orderOfEmission.length; i++) {
      if (this.orderOfEmission[i] !== this.expectedOrder[i]) {
        throw new Error(`order emitted differs in content ${dl()}`);
      }
    }

    debug(`Events Emitted: ${JSON.stringify(this.orderOfEmission)}`);
  }
}

suite(testing.suiteName(), () => {
  let monitor;

  suiteSetup(async () => {
    monitor = MonitorManager.setup({
      serviceName: 'lib-iterate',
      fake: true,
      debug: true,
      verify: true,
    });
  });

  suiteTeardown(() => {
    monitor.manager.reset();
  });

  const runWithFakeTime = fn => {
    return testing.runWithFakeTime(fn, {
      systemTime: 0,
    });
  };

  test(
    'should be able to start and stop',
    runWithFakeTime(async () => {
      let iterations = 0;

      const i = new subject({
        name: 'foo',
        monitor,
        maxIterationTime: 3000,
        waitTime: 1000,
        watchDog: 0,
        handler: async _watchdog => {
          debug('iterate!');
          iterations++;
          return 1;
        },
      });

      let err = null;
      i.on('error', e => {
        err = e;
      });
      i.on('stopped', () => {
        err = new Error('unexpected stopped event');
      });

      i.start();

      await testing.sleep(5000);

      assume(err).to.equal(null);
      assume(iterations).equals(5);
      assume(i.keepGoing).is.ok();
      await i.stop();
      assume(i.keepGoing).is.not.ok();
      assume(monitor.manager.messages.length).equals(5);
      monitor.manager.messages.forEach(message => {
        assume(message.Fields.status).equals('success');
      });
    })
  );

  test(
    'should stop after current iteration completes',
    runWithFakeTime(async () => {
      const i = new subject({
        name: 'foo',
        monitor,
        maxIterationTime: 3000,
        waitTime: 10,
        maxIterations: 5,
        watchDog: 0,
        handler: async _watchdog => {
          await testing.sleep(500);
        },
      });

      i.start();
      await i.stop();

      assume(monitor.manager.messages.length).atleast(5);
      assume(monitor.manager.messages[0].Type).equals('monitor.periodic');

      assume(Date.now()).atleast(500);
    })
  );

  test(
    'should stop in the midst of waitTime',
    runWithFakeTime(async () => {
      const i = new subject({
        name: 'foo',
        monitor,
        maxIterationTime: 3000,
        waitTime: 1000,
        maxIterations: 2,
        watchDog: 0,
        handler: async _watchdog => {
          await testing.sleep(500);
        },
      });

      i.start();
      await testing.sleep(1000);
      await i.stop();

      assume(Date.now()).between(1000, 1100);
    })
  );

  test(
    'should stop after correct number of iterations',
    runWithFakeTime(async () => {
      let iterations = 0;

      const i = new subject({
        name: 'foo',
        monitor,
        maxIterationTime: 3000,
        waitTime: 10,
        maxIterations: 5,
        watchDog: 0,
        handler: async _watchdog => {
          debug('iterate!');
          iterations++;
          return 1;
        },
      });

      i.start();

      await new Promise(resolve => {
        i.on('stopped', resolve);
      });

      assume(iterations).equals(5);
      assume(i.keepGoing).is.not.ok();
    })
  );

  test(
    'should emit error when iteration watchdog expires',
    runWithFakeTime(async () => {
      const i = new subject({
        name: 'foo',
        monitor,
        maxIterationTime: 5000,
        watchdogTime: 1000,
        waitTime: 1000,
        maxFailures: 1,
        handler: async _watchdog => {
          return testing.sleep(2000);
        },
      });

      let err = null;
      i.on('error', e => {
        err = e;
      });

      i.start();
      await testing.sleep(1500);
      i.stop();

      assume(i.keepGoing).is.not.ok();
      assume(err).matches(/watchdog exceeded/);
    })
  );

  test(
    'should emit error when overall iteration limit is hit',
    runWithFakeTime(async () => {
      const i = new subject({
        name: 'foo',
        monitor,
        maxIterationTime: 1000,
        waitTime: 1000,
        maxFailures: 1,
        handler: async watchdog => {
          watchdog.stop();
          return new Promise((res, _rej) => {
            setTimeout(() => {
              return res();
            }, 5000);
          });
        },
      });

      let err = null;
      i.on('error', e => {
        err = e;
      });

      i.start();
      await testing.sleep(1500);
      i.stop();

      assume(i.keepGoing).is.not.ok();
      assume(err).matches(/Iteration exceeded maximum time allowed/);
    })
  );

  test(
    'should emit iteration-failure when async handler fails',
    runWithFakeTime(async () => {
      const i = new subject({
        name: 'foo',
        monitor,
        maxIterationTime: 1000,
        waitTime: 1000,
        maxFailures: 100,
        handler: async _watchdog => {
          throw new Error('uhoh');
        },
      });

      let sawEvent = false;
      i.on('iteration-failure', () => {
        sawEvent = true;
      });

      i.start();
      await testing.sleep(500);
      i.stop();

      assume(i.keepGoing).is.not.ok();
      assume(sawEvent).is.ok();
    })
  );

  test(
    'should emit iteration-failure when sync handler fails',
    runWithFakeTime(async () => {
      const i = new subject({
        name: 'foo',
        monitor,
        maxIterationTime: 1000,
        waitTime: 1000,
        maxFailures: 100,
        handler: _watchdog => {
          throw new Error('uhoh');
        },
      });

      let sawEvent = false;
      i.on('iteration-failure', () => {
        sawEvent = true;
      });

      i.start();
      await testing.sleep(500);
      i.stop();

      assume(i.keepGoing).is.not.ok();
      assume(sawEvent).is.ok();
    })
  );

  test(
    'should emit iteration-failure when iteration is too quick',
    runWithFakeTime(async () => {
      const i = new subject({
        name: 'foo',
        monitor,
        maxIterationTime: 12000,
        minIterationTime: 10000,
        waitTime: 1000,
        watchDog: 0,
        handler: async _watchdog => {
          await testing.sleep(100);
        },
      });

      let iterFailed = false;
      i.on('iteration-failure', () => {
        iterFailed = true;
      });

      i.start();
      await testing.sleep(300);
      i.stop();

      assume(iterFailed).is.ok();
    })
  );

  test(
    'should emit error after too many failures',
    runWithFakeTime(async () => {
      const i = new subject({
        name: 'foo',
        monitor,
        maxIterationTime: 12000,
        maxFailures: 1,
        waitTime: 1000,
        handler: async _watchdog => {
          throw new Error('uhoh');
        },
      });

      let err = null;
      i.on('error', e => {
        err = e;
      });

      i.start();
      await testing.sleep(1500);
      i.stop();

      assume(i.keepGoing).is.not.ok();
      assume(err).matches(/uhoh/);
    })
  );

  test(
    'should emit correct events for single iteration',
    runWithFakeTime(async () => {
      const i = new subject({
        name: 'foo',
        monitor,
        maxIterationTime: 3000,
        waitTime: 1000,
        handler: async _watchdog => {
          debug('iterate!');
        },
      });

      const events = new IterateEvents(i, [
        'started',
        'iteration-start',
        'iteration-success',
        'iteration-complete',
        'stopped',
      ]);

      i.start();
      await i.stop();

      events.assert();
    })
  );

  test(
    'should emit correct events with maxIterations',
    runWithFakeTime(async () => {
      const i = new subject({
        name: 'foo',
        monitor,
        maxIterationTime: 3000,
        maxIterations: 1,
        waitTime: 1000,
        handler: async _watchdog => {
          debug('iterate!');
        },
      });

      const events = new IterateEvents(i, [
        'started',
        'iteration-start',
        'iteration-success',
        'iteration-complete',
        'stopped',
      ]);

      i.start();
      await testing.sleep(2000);
      await i.stop();

      events.assert();
    })
  );

  suite('allowOverlap: false', () => {
    test(
      'a timed-out handler is waited for and not called again, and its watchdog spans iterations',
      runWithFakeTime(async () => {
        monitor.manager.reset();
        let calls = 0;
        let running = 0;
        let maxRunning = 0;
        let finished = 0;

        const i = new subject({
          name: 'foo',
          monitor,
          maxIterationTime: 1000,
          watchdogTime: 800,
          waitTime: 100,
          allowOverlap: false,
          handler: async watchdog => {
            calls++;
            running++;
            maxRunning = Math.max(maxRunning, running);
            // 2500ms of work in total, with progress every 500ms
            for (let n = 0; n < 5; n++) {
              await testing.sleep(500);
              watchdog.touch();
            }
            running--;
            finished++;
          },
        });

        i.start();
        await testing.sleep(2000);
        await i.stop();

        assume(calls).equals(1);
        assume(maxRunning).equals(1);
        assume(finished).equals(1); // stop() waited for the handler left running by the timeout
        const logged = JSON.stringify(monitor.manager.messages);
        assume(logged).matches(/Iteration exceeded maximum time allowed/);
        assume(logged).not.matches(/watchdog exceeded/);
      })
    );

    test(
      'an expired watchdog fails waiting iterations immediately',
      runWithFakeTime(async () => {
        const i = new subject({
          name: 'foo',
          monitor,
          maxIterationTime: 10000,
          watchdogTime: 500,
          waitTime: 100,
          maxFailures: 3,
          allowOverlap: false,
          handler: async watchdog => {
            await testing.sleep(300);
            watchdog.touch();
            await testing.sleep(5000); // stalled
          },
        });

        let err = null;
        let errorAt = null;
        i.on('error', e => {
          err = e;
          errorAt = Date.now();
        });

        i.start();
        await testing.sleep(1500);
        await i.stop();

        assume(err).matches(/watchdog exceeded/);
        // expired at 800ms, then the waiting iterations fail right away: well before
        // maxIterationTime (10s) or the stalled handler finishing (5.3s)
        assume(errorAt).atmost(2000);
      })
    );
  });

  suite('event emission ordering', () => {
    test(
      'should be correct with maxFailures and maxIterations',
      runWithFakeTime(async () => {
        const i = new subject({
          name: 'foo',
          monitor,
          maxIterationTime: 3000,
          maxIterations: 1,
          maxFailures: 1,
          waitTime: 1000,
          handler: async _watchdog => {
            debug('iterate!');
            throw new Error('hi');
          },
        });

        const events = new IterateEvents(i, [
          'started',
          'iteration-start',
          'iteration-failure',
          'iteration-complete',
          'error',
          'stopped',
        ]);

        i.start();
        await i.stop();

        events.assert();
      })
    );

    test(
      'should be correct with maxFailures only',
      runWithFakeTime(async () => {
        const i = new subject({
          name: 'foo',
          monitor,
          maxIterationTime: 3000,
          maxFailures: 1,
          waitTime: 1000,
          handler: async _watchdog => {
            debug('iterate!');
            throw new Error('hi');
          },
        });

        const events = new IterateEvents(i, [
          'started',
          'iteration-start',
          'iteration-failure',
          'iteration-complete',
          'error',
          'stopped',
        ]);

        i.start();
        await i.stop();

        events.assert();
      })
    );

    test(
      'should be correct when handler takes too little time',
      runWithFakeTime(async () => {
        const i = new subject({
          name: 'foo',
          monitor,
          maxIterationTime: 3000,
          minIterationTime: 100000,
          maxFailures: 1,
          waitTime: 1000,
          handler: async _watchdog => {
            return true;
          },
        });

        const events = new IterateEvents(i, [
          'started',
          'iteration-start',
          'iteration-failure',
          'iteration-complete',
          'error',
          'stopped',
        ]);

        i.start();
        await i.stop();

        events.assert();
      })
    );

    test(
      'should be correct when handler takes too long (incremental watchdog)',
      runWithFakeTime(async () => {
        const i = new subject({
          name: 'foo',
          monitor,
          maxIterationTime: 5000,
          maxFailures: 1,
          watchdogTime: 100,
          waitTime: 1000,
          handler: async _watchdog => {
            await testing.sleep(3000);
          },
        });

        const events = new IterateEvents(i, [
          'started',
          'iteration-start',
          'iteration-failure',
          'iteration-complete',
          'error',
          'stopped',
        ]);

        i.start();
        await i.stop();

        events.assert();
      })
    );

    test(
      'should be correct when handler takes too long (overall time)',
      runWithFakeTime(async () => {
        const i = new subject({
          name: 'foo',
          monitor,
          maxIterationTime: 3000,
          maxFailures: 1,
          waitTime: 1000,
          handler: async _watchdog => {
            await testing.sleep(6000);
          },
        });

        const events = new IterateEvents(i, [
          'started',
          'iteration-start',
          'iteration-failure',
          'iteration-complete',
          'error',
          'stopped',
        ]);

        i.start();
        await i.stop();

        events.assert();
      })
    );

    test(
      'should be correct with mixed results',
      runWithFakeTime(async () => {
        let iterations = 0;

        const i = new subject({
          name: 'foo',
          monitor,
          maxIterationTime: 3000,
          maxIterations: 6,
          maxFailures: 5,
          waitTime: 1000,
          handler: async _watchdog => {
            if (iterations++ % 2 === 0) {
              throw new Error('even, so failing');
            } else {
              return 'odd, so working';
            }
          },
        });

        const events = new IterateEvents(i, [
          'started',
          'iteration-start',
          'iteration-failure',
          'iteration-complete',
          'iteration-start',
          'iteration-success',
          'iteration-complete',
          'iteration-start',
          'iteration-failure',
          'iteration-complete',
          'iteration-start',
          'iteration-success',
          'iteration-complete',
          'iteration-start',
          'iteration-failure',
          'iteration-complete',
          'iteration-start',
          'iteration-success',
          'iteration-complete',
          'stopped',
        ]);

        i.start();

        // wait for the maxIterations to take effect..
        await new Promise(resolve => {
          i.on('stopped', resolve);
        });

        events.assert();
      })
    );
  });
});
