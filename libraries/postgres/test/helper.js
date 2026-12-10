import pg from 'pg';
import { withMonitor, TEST_DB_URL_MISSING } from '@taskcluster/lib-testing';
import { MonitorManager } from '@taskcluster/lib-monitor';
const testDbUrl = process.env.TEST_DB_URL;

withMonitor({}, { noLoader: true });

const monitor = MonitorManager.setup({
  serviceName: 'tc-lib-postgres',
  fake: true,
  debug: true,
  validate: true,
});

/**
 * dbSuite(..) is a replacement for suite(..) that sets this.dbUrl and clears
 * the database before each test.
 */
const helper = {
  dbSuite: undefined,
  dbUrl: undefined,
  monitor,
};

helper.dbSuite = (...args) => {
  suite(...args.slice(0, -1), function () {
    if (!testDbUrl) {
      throw new Error(TEST_DB_URL_MISSING);
    }
    suiteSetup('setup database', () => {
      helper.dbUrl = testDbUrl;
    });
    setup('clear database', async () => {
      await clearDb(testDbUrl);
    });
    args[args.length - 1].call(this);
  });
};

const clearDb = async dbUrl => {
  const client = new pg.Client({ connectionString: dbUrl });
  await client.connect();
  try {
    await client.query(`drop schema if exists public cascade`);
    await client.query(`create schema public`);
  } finally {
    await client.end();
  }
};

export default helper;
