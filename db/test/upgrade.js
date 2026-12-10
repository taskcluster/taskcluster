// Upgrade an empty test database to the latest version using the real
// `yarn db:upgrade` entry point (db/src/main.js), as a deployment does.  The
// per-service `test_*` users are (re)created first.
import { spawnSync } from 'node:child_process';
import { fileURLToPath } from 'node:url';
import { resetDb, TEST_DB_URL_MISSING } from '@taskcluster/lib-testing';

const main = async () => {
  const adminDbUrl = process.env.TEST_DB_URL;
  if (!adminDbUrl) {
    console.error(TEST_DB_URL_MISSING);
    process.exit(1);
  }
  await resetDb();
  const mainJs = fileURLToPath(new URL('../src/main.js', import.meta.url));
  const { status } = spawnSync(process.execPath, [mainJs, 'upgrade'], {
    stdio: 'inherit',
    env: { ...process.env, ADMIN_DB_URL: adminDbUrl, USERNAME_PREFIX: 'test' },
  });
  process.exit(status ?? 1);
};

main().catch(err => {
  console.log(err);
  process.exit(1);
});
