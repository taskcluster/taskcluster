import helper from '../helper.js';
import assert from 'node:assert';
import testing from '@taskcluster/lib-testing';

const THIS_VERSION = parseInt(/.*\/0*(\d+)_test\.js/.exec(import.meta.url)[1], 10);

suite(testing.suiteName(), () => {
  helper.withDbForVersion();

  // builds tg-1..tg-30 are a month old. The odd ones still have a Queue task group
  helper.dbVersionTest({
    version: THIS_VERSION,
    onlineMigration: true,
    onlineDowngrade: false,
    createData: async client => {
      await client.query(`
        insert into github_builds (organization, repository, sha, task_group_id, state, created, updated,
                                   installation_id, event_type, event_id)
        select 'org', 'repo', 'sha', 'tg-' || i, 'success', now() - interval '30 days', now(), 1, 'push', 'evt'
        from generate_series(1, 30) as i`);
      await client.query(`
        insert into task_groups (task_group_id, scheduler_id, expires)
        select 'tg-' || i, 'sched', now() + interval '60 days'
        from generate_series(1, 30, 2) as i`);
    },
    startCheck: async client => {
      await helper.assertNoTableColumn('github_builds', 'expires');
      const res = await client.query('select count(*)::int n from github_builds');
      assert.equal(res.rows[0].n, 30);
    },
    concurrentCheck: async client => {
      const res = await client.query(`select organization from get_github_build_pr('tg-1')`);
      assert.equal(res.rows[0].organization, 'org');
    },
    finishedCheck: async client => {
      const res = await client.query(`
        select task_group_id, expires > now() as live from github_builds order by task_group_id`);
      assert.equal(res.rows.length, 30);
      for (const { task_group_id, live } of res.rows) {
        const hasGroup = parseInt(task_group_id.slice(3), 10) % 2 === 1;
        assert.equal(live, hasGroup, `${task_group_id} expiry`);
      }
    },
  });
});
