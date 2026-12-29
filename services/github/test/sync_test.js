import helper from './helper.js';
import assert from 'node:assert';
import _ from 'lodash';
import sinon from 'sinon';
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

  const syncedOwners = async () => {
    // the loader remembers components, so drop this one to have it run again
    helper.load.remove('syncInstallations');
    await helper.load('syncInstallations');
    return (await helper.db.fns.get_github_integrations(null, null)).map(({ owner }) => owner);
  };

  test('sync handles more than one page of installations', async () => {
    const owners = _.range(150).map(i => `owner-${i}`);
    for (const [i, owner] of owners.entries()) {
      github.createInstall(20000 + i, owner, ['repo']);
    }

    assert.deepEqual(await syncedOwners(), owners);
  });

  test('sync removes uninstalled and suspended installations', async () => {
    github.createInstall(12345, 'active', ['repo']);
    github.createInstall(12346, 'suspended', ['repo']);
    github.createInstall(12347, 'uninstalled', ['repo']);
    assert.deepEqual(await syncedOwners(), ['active', 'suspended', 'uninstalled']);

    github.inst(12346)._suspendedAt = '2026-12-17T00:00:00Z';
    delete github.installations[12347];
    assert.deepEqual(await syncedOwners(), ['active']);
  });

  test('sync does not undo changes made while it is running', async () => {
    github.createInstall(1, 'uninstalled', ['repo']);
    github.createInstall(2, 'reinstalled', ['repo']);
    assert.deepEqual(await syncedOwners(), ['uninstalled', 'reinstalled']);

    const getAppGithub = github.getAppGithub.bind(github);
    sinon.stub(github, 'getAppGithub').callsFake(async () => {
      const gh = await getAppGithub();
      const { iterator } = gh.paginate;
      gh.paginate.iterator = async function* (...args) {
        yield* iterator(...args);
        // webhooks that arrive after GitHub listed the installations
        await helper.db.fns.delete_github_integration(1);
        await helper.db.fns.upsert_github_integration('reinstalled', 3);
        await helper.db.fns.upsert_github_integration('new-owner', 12345);
      };
      return gh;
    });
    try {
      await syncedOwners();
      assert.deepEqual(await helper.db.fns.get_github_integrations(null, null), [
        { owner: 'reinstalled', installation_id: 3 },
        { owner: 'new-owner', installation_id: 12345 },
      ]);
    } finally {
      sinon.restore();
    }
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
