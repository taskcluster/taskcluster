import path from 'node:path';
import assert from 'node:assert';
import pg from 'pg';
const { Client } = pg;
import { Schema, ignorePgErrors, UNDEFINED_OBJECT, UNDEFINED_TABLE } from '@taskcluster/lib-postgres';
import tcdb from '@taskcluster/db';
import { URL } from 'node:url';

const __dirname = new URL('.', import.meta.url).pathname;
const testDbUrl = process.env.TEST_DB_URL;

// error message for when TEST_DB_URL is missing, shared by everything that needs a test database
export const TEST_DB_URL_MISSING = [
  'TEST_DB_URL is not set; these tests need a Postgres 15 server. For example:',
  '  docker compose up -d postgres',
  '  export TEST_DB_URL=postgresql://postgres@localhost:5432/taskcluster-test',
  'The tests drop and recreate the public schema: never point TEST_DB_URL at a database with useful data.',
  'See dev-docs/development-process.md#postgres for details.',
].join('\n');

// useful for tests
export const resetDb = async () => {
  const client = new Client({ connectionString: testDbUrl });
  await client.connect();
  try {
    // completely reset the DB contents
    await client.query(`drop schema if exists public cascade`);
    await client.query(`create schema public`);

    // get the password portion of the testDbUrl, and use the same for each of
    // the service accounts.  In the common case of testing with Docker, this
    // is empty.
    const url = new URL(testDbUrl);
    const password = url.password;

    // get a list of services that have any access from the schema
    const schema = Schema.fromDbDirectory(path.join(__dirname, '../../../db'));

    // and reset/create a user for each one..
    for (const serviceName of schema.access.serviceNames()) {
      const serviceUsername = `test_${serviceName.replace(/-/g, '_')}`;
      await ignorePgErrors(client.query(`drop owned by ${serviceUsername}`), UNDEFINED_OBJECT);
      await ignorePgErrors(client.query(`drop user ${serviceUsername}`), UNDEFINED_OBJECT);
      if (password) {
        await client.query(`create user ${serviceUsername} PASSWORD '${password}'`);
      } else {
        await client.query(`create user ${serviceUsername}`);
      }
    }
  } finally {
    await client.end();
  }
};

// useful for tests
export const resetTables = async ({ tableNames }) => {
  const client = new Client({ connectionString: testDbUrl });
  await client.connect();
  try {
    await ignorePgErrors(client.query(`truncate ${tableNames.join(', ')}`), UNDEFINED_TABLE);
  } finally {
    await client.end();
  }
};

/**
 * withDb:
 *
 * - set up helper.db as a Database, and upgrade that database to the most recent version.
 *
 * It's up to the caller to set up and clear any data between test cases.
 */
export const withDb = (_mock, skipping, helper, serviceName) => {
  assert(testDbUrl, TEST_DB_URL_MISSING);

  suiteSetup('withDb', async function () {
    if (skipping()) {
      return;
    }
    this.timeout(120_000);
    const dbCryptoKeys = [
      {
        id: 'azure',
        algo: 'aes-256',
        key: 'aSdtIGJzdGFjayEgaGVsbG8gZnV0dXJlIHBlcnNvbgo',
      },
    ];

    const start = Date.now();
    await resetDb();
    const resetDone = Date.now();

    // upgrade..
    await tcdb.upgrade({
      adminDbUrl: testDbUrl,
      usernamePrefix: 'test',
      useDbDirectory: true,
    });
    const upgradeDone = Date.now();

    let serviceDbUrl = new URL(testDbUrl);
    serviceDbUrl.username = `test_${serviceName.replace(/-/g, '_')}`;
    serviceDbUrl = serviceDbUrl.toString();

    helper.db = await tcdb.setup({
      readDbUrl: serviceDbUrl,
      writeDbUrl: serviceDbUrl,
      serviceName,
      useDbDirectory: true,
      monitor: false,
      dbCryptoKeys,
    });
    const setupDone = Date.now();
    if (setupDone - start >= 30_000) {
      console.warn(
        `Slow withDb (${serviceName}): reset ${resetDone - start}ms, ` +
          `upgrade ${upgradeDone - resetDone}ms, setup ${setupDone - upgradeDone}ms`
      );
    }

    // wrap the withClient method as a convenience
    helper.withDbClient = fn => helper.db._withClient('write', fn);
    helper.withAdminDbClient = async fn => {
      const client = new Client({ connectionString: testDbUrl });
      await client.connect();
      try {
        await fn(client);
      } finally {
        await client.end();
      }
    };

    if (helper.load) {
      helper.load.inject('db', helper.db);
    }
  });

  suiteTeardown('withDb', async () => {
    if (skipping()) {
      return;
    }
    if (helper.db) {
      await helper.db.close();
    }
    delete helper.db;
  });
};
