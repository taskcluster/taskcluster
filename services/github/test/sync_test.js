import helper from './helper.js';
import assert from 'node:assert';
import testing from '@taskcluster/lib-testing';

/**
 * Tests of installation syncing
 */
helper.secrets.mockSuite(testing.suiteName(), [], (mock, skipping) => {
  helper.withDb(mock, skipping);
  helper.withFakeGithub();
  helper.withPulse(skipping);
  helper.withServer(skipping);
  helper.resetTables();

  let github;

  suiteSetup(async () => {
    if (skipping()) {
      return;
    }

    github = await helper.load('github');
  });

  test('integration installation', async () => {
    let result = await helper.apiClient.repository('abc123', 'coolRepo');
    assert.deepEqual(result, { installed: false });
    github.createInstall(12345, 'abc123', ['coolRepo']);
    github.createInstall(12346, 'abc124', ['coolerRepo']);
    github.createInstall(12347, 'abc125', ['coolestRepo']);

    await helper.load('syncInstallations');

    result = await helper.apiClient.repository('abc123', 'coolRepo');
    result = await helper.apiClient.repository('abc124', 'coolerRepo');
    result = await helper.apiClient.repository('abc125', 'coolestRepo');
    assert.deepEqual(result, { installed: true });
  });

  test('expireBuilds removes expired builds', async () => {
    const now = new Date();
    for (const id of ['expired', 'live']) {
      await helper.db.fns.create_github_build_pr('o', 'r', 'sha', id, 'pending', now, now, 1, 'push', 'evt', null);
    }
    await helper.withDbClient(c =>
      c.query("update github_builds set expires = $1 where task_group_id = 'expired'", [new Date(Date.now() - 1000)])
    );
    await helper.load('expireBuilds');
    assert.deepEqual(await helper.db.fns.get_github_build_2('expired'), []);
    assert.equal((await helper.db.fns.get_github_build_2('live')).length, 1);
  });
});
