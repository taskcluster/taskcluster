import { strict as assert } from 'node:assert';
import testing from '@taskcluster/lib-testing';
import tc from '@taskcluster/client';
const { fromNow } = tc;
import helper from '../helper.js';
import slugid from 'slugid';

suite(testing.suiteName(), () => {
  helper.withDbForProcs({ serviceName: 'github' });

  setup('reset table', async () => {
    await helper.withDbClient(async client => {
      await client.query('delete from github_builds');
      await client.query('delete from github_integrations');
    });
  });

  suite('github_builds', () => {
    const task_group_prefix = 'foobar';
    const builds = [];
    for (let i = 0; i < 10; i++) {
      builds[i] = {
        organization: 'org',
        repository: 'repo',
        sha: slugid.v4(),
        task_group_id: `${task_group_prefix}-${i}`,
        state: 'success',
        created: fromNow(`-${i} weeks`),
        updated: fromNow(`-${i} days`),
        installation_id: 1234,
        event_type: 'something',
        event_id: 'whatever',
      };
    }

    const create_build = async (db, build) =>
      await db.deprecatedFns.create_github_build(
        build.organization,
        build.repository,
        build.sha,
        build.task_group_id,
        build.state,
        build.created,
        build.updated,
        build.installation_id,
        build.event_type,
        build.event_id
      );

    helper.dbTest('create and get', async (db, _isFake) => {
      await create_build(db, builds[0]);
      const [fetched] = await db.deprecatedFns.get_github_build(builds[0].task_group_id);
      assert(fetched.etag);
      delete fetched.etag;
      assert.deepEqual(fetched, builds[0]);

      assert.deepEqual([], await db.deprecatedFns.get_github_build(null));
      assert.deepEqual([], await db.deprecatedFns.get_github_build('doesntexist'));

      await assert.rejects(async () => {
        await create_build(db, builds[0]);
      }, /duplicate key value violates unique constraint/);
    });
    helper.dbTest('list', async (db, _isFake) => {
      for (let i = 0; i < 10; i++) {
        await create_build(db, builds[i]);
      }
      const fetched = await db.deprecatedFns.get_github_builds(null, null, null, null, null);
      assert.equal(fetched.length, 10);
      fetched.forEach((build, i) => {
        assert(build.etag);
        delete build.etag;
        assert.deepEqual(build, builds[builds.length - i - 1]);
      });
    });
    helper.dbTest('delete', async (db, _isFake) => {
      await create_build(db, builds[0]);
      const [fetched] = await db.deprecatedFns.get_github_build(builds[0].task_group_id);
      assert(fetched.etag);
      delete fetched.etag;
      assert.deepEqual(fetched, builds[0]);
      await db.fns.delete_github_build(builds[0].task_group_id);
      assert.deepEqual(await db.deprecatedFns.get_github_build(builds[0].task_group_id), []);
    });
    helper.dbTest('set state', async (db, _isFake) => {
      await create_build(db, builds[0]);
      const [fetched] = await db.deprecatedFns.get_github_build(builds[0].task_group_id);
      await db.fns.set_github_build_state(builds[0].task_group_id, 'huh');
      const [updated] = await db.deprecatedFns.get_github_build(builds[0].task_group_id);
      assert.notEqual(fetched.etag, updated.etag);
      assert.notEqual(fetched.updated, updated.updated);
      assert.equal(fetched.state, 'success');
      assert.equal(updated.state, 'huh');
      delete fetched.etag;
      delete updated.etag;
      delete fetched.state;
      delete updated.state;
      delete fetched.updated;
      delete updated.updated;
      assert.deepEqual(fetched, updated);

      // Now check that it throws if you try to updated something not there
      await assert.rejects(async () => {
        await db.fns.set_github_build_state('notagroup', 'huh');
      }, /no such row/);
    });
  });

  suite('github_builds with pull_request_number', () => {
    const task_group_prefix = 'foobar';
    const builds = [];
    for (let i = 0; i < 10; i++) {
      builds[i] = {
        organization: 'org',
        repository: 'repo',
        sha: slugid.v4(),
        task_group_id: `${task_group_prefix}-${i}`,
        state: 'success',
        created: fromNow(`-${i} weeks`),
        updated: fromNow(`-${i} days`),
        installation_id: 1234,
        event_type: 'something',
        event_id: 'whatever',
        pull_request_number: 1000 + i,
      };
    }

    const create_build = async (db, build) =>
      await db.fns.create_github_build_pr(
        build.organization,
        build.repository,
        build.sha,
        build.task_group_id,
        build.state,
        build.created,
        build.updated,
        build.installation_id,
        build.event_type,
        build.event_id,
        build.pull_request_number
      );

    helper.dbTest('create and get', async (db, _isFake) => {
      await create_build(db, builds[0]);
      const [fetched] = await db.deprecatedFns.get_github_build_pr(builds[0].task_group_id);
      assert(fetched.etag);
      delete fetched.etag;
      assert.deepEqual(fetched, builds[0]);

      assert.deepEqual([], await db.deprecatedFns.get_github_build_pr(null));
      assert.deepEqual([], await db.deprecatedFns.get_github_build_pr('doesntexist'));

      await assert.rejects(async () => {
        await create_build(db, builds[0]);
      }, /duplicate key value violates unique constraint/);
    });
    helper.dbTest('list', async (db, _isFake) => {
      for (let i = 0; i < 10; i++) {
        await create_build(db, builds[i]);
      }
      const fetched = await db.deprecatedFns.get_github_builds_pr(null, null, null, null, null, null);
      assert.equal(fetched.length, 10);
      fetched.forEach((build, i) => {
        assert(build.etag);
        delete build.etag;
        assert.deepEqual(build, builds[builds.length - i - 1]);
      });

      // list by PR
      const prBuilds = await db.deprecatedFns.get_github_builds_pr(
        null,
        null,
        null,
        null,
        null,
        builds[0].pull_request_number
      );
      assert.equal(prBuilds.length, 1);
      assert.deepEqual(prBuilds[0].pull_request_number, builds[0].pull_request_number);
    });
    helper.dbTest('list pending', async (db, _isFake) => {
      for (let i = 0; i < 10; i++) {
        await create_build(db, { ...builds[i], state: i < 5 ? 'pending' : 'success' });
      }
      const fetched = await db.fns.get_pending_github_builds(null, null, 'org', 'repo', null, null);
      assert.equal(fetched.length, 5);

      // list by PR
      const prBuilds = await db.fns.get_pending_github_builds(
        null,
        null,
        'org',
        'repo',
        null,
        builds[0].pull_request_number
      );
      assert.equal(prBuilds.length, 1);
      assert.deepEqual(prBuilds[0].pull_request_number, builds[0].pull_request_number);
    });
    helper.dbTest('delete', async (db, _isFake) => {
      await create_build(db, builds[0]);
      const [fetched] = await db.deprecatedFns.get_github_build_pr(builds[0].task_group_id);
      assert(fetched.etag);
      delete fetched.etag;
      assert.deepEqual(fetched, builds[0]);
      await db.fns.delete_github_build(builds[0].task_group_id);
      assert.deepEqual(await db.deprecatedFns.get_github_build_pr(builds[0].task_group_id), []);
    });
    helper.dbTest('set state', async (db, _isFake) => {
      await create_build(db, builds[0]);
      const [fetched] = await db.deprecatedFns.get_github_build_pr(builds[0].task_group_id);
      await db.fns.set_github_build_state(builds[0].task_group_id, 'huh');
      const [updated] = await db.deprecatedFns.get_github_build_pr(builds[0].task_group_id);
      assert.notEqual(fetched.etag, updated.etag);
      assert.notEqual(fetched.updated, updated.updated);
      assert.equal(fetched.state, 'success');
      assert.equal(updated.state, 'huh');
      delete fetched.etag;
      delete updated.etag;
      delete fetched.state;
      delete updated.state;
      delete fetched.updated;
      delete updated.updated;
      assert.deepEqual(fetched, updated);

      // Now check that it throws if you try to updated something not there
      await assert.rejects(async () => {
        await db.fns.set_github_build_state('notagroup', 'huh');
      }, /no such row/);
    });
  });

  suite('github_integrations', () => {
    const integrations = [];
    for (let i = 0; i < 10; i++) {
      integrations[i] = {
        owner: `user-${i}`,
        installation_id: i,
      };
    }

    const upsert_integration = async (db, integration) =>
      await db.fns.upsert_github_integration(integration.owner, integration.installation_id);

    helper.dbTest('create and get', async (db, _isFake) => {
      await upsert_integration(db, integrations[0]);
      let [fetched] = await db.fns.get_github_integration(integrations[0].owner);
      assert.deepEqual(fetched, integrations[0]);

      assert.deepEqual([], await db.fns.get_github_integration(null));
      assert.deepEqual([], await db.fns.get_github_integration('doesntexist'));

      // this should not reject, just overwrite
      await upsert_integration(db, { ...integrations[0], installation_id: 12345 });
      [fetched] = await db.fns.get_github_integration(integrations[0].owner);
      assert.deepEqual(fetched, { ...integrations[0], installation_id: 12345 });
    });
    helper.dbTest('delete', async (db, _isFake) => {
      await upsert_integration(db, integrations[0]);
      await upsert_integration(db, integrations[1]);

      await db.fns.delete_github_integration(integrations[0].installation_id);
      assert.deepEqual(await db.fns.get_github_integrations(null, null), [integrations[1]]);

      // deleting again is not an error
      await db.fns.delete_github_integration(integrations[0].installation_id);
      assert.deepEqual(await db.fns.get_github_integrations(null, null), [integrations[1]]);
    });
    helper.dbTest('delete does not affect a newer installation of the same owner', async (db, _isFake) => {
      await upsert_integration(db, integrations[0]);
      await upsert_integration(db, { ...integrations[0], installation_id: 12345 });

      await db.fns.delete_github_integration(integrations[0].installation_id);
      const [fetched] = await db.fns.get_github_integration(integrations[0].owner);
      assert.deepEqual(fetched, { ...integrations[0], installation_id: 12345 });
    });
    helper.dbTest('list', async (db, _isFake) => {
      for (let i = 0; i < 10; i++) {
        await upsert_integration(db, integrations[i]);
      }
      const fetched = await db.fns.get_github_integrations(null, null);
      assert.equal(fetched.length, 10);
      fetched.forEach((integration, i) => {
        assert.deepEqual(integration, integrations[i]);
      });
    });
  });

  suite('github_checks', () => {
    const checks = [];
    for (let i = 0; i < 10; i++) {
      checks[i] = {
        task_group_id: slugid.v4(),
        task_id: slugid.v4(),
        check_suite_id: `suite-${i}`,
        check_run_id: `run-${i}`,
      };
    }

    const create_check = async (db, check) =>
      await db.fns.create_github_check(check.task_group_id, check.task_id, check.check_suite_id, check.check_run_id);

    helper.dbTest('create and get', async (db, _isFake) => {
      await create_check(db, checks[0]);
      const [fetched] = await db.deprecatedFns.get_github_check_by_task_id(checks[0].task_id);
      assert.deepEqual(fetched, checks[0]);

      const [fetched2] = await db.fns.get_github_check_by_task_group_and_task_id(
        checks[0].task_group_id,
        checks[0].task_id
      );
      assert.deepEqual(fetched2, checks[0]);

      assert.deepEqual([], await db.deprecatedFns.get_github_check_by_task_id(null));
      assert.deepEqual([], await db.fns.get_github_check_by_task_group_and_task_id(null, null));
      assert.deepEqual([], await db.deprecatedFns.get_github_check_by_task_id('doesntexist'));
    });

    helper.dbTest('create idempotency', async (db, _isFake) => {
      await create_check(db, checks[0]);
      await create_check(db, { ...checks[0], check_run_id: 'abc' });
      const [fetched] = await db.deprecatedFns.get_github_check_by_task_id(checks[0].task_id);
      assert.deepEqual(fetched, { ...checks[0], check_run_id: 'abc' });
    });

    helper.dbTest('get by check run id', async db => {
      await create_check(db, checks[0]);
      const [fetched] = await db.fns.get_github_check_by_run_id(checks[0].check_suite_id, checks[0].check_run_id);

      assert.deepEqual(fetched, checks[0]);
      assert.deepEqual([], await db.fns.get_github_check_by_run_id('-not-a-suite-id', 'fake-check-run'));
    });

    helper.dbTest('get by task group id', async db => {
      await create_check(db, checks[0]);
      const [fetched] = await db.fns.get_github_checks_by_task_group_id({
        page_size_in: 10,
        page_offset_in: 0,
        task_group_id_in: checks[0].task_group_id,
      });

      assert.deepEqual(fetched, checks[0]);
      assert.deepEqual(
        [],
        await db.fns.get_github_checks_by_task_group_id({
          page_size_in: 10,
          page_offset_in: 0,
          task_group_id_in: '-not-a-task-group-id',
        })
      );
    });
  });

  suite('build expiry', () => {
    const setExpires = (task_group_id, expires) =>
      helper.withDbClient(c =>
        c.query('update github_builds set expires = $2 where task_group_id = $1', [task_group_id, expires])
      );
    const addBuild = async (db, task_group_id, expires) => {
      const now = new Date();
      await db.fns.create_github_build_pr(
        'org',
        'repo',
        'sha',
        task_group_id,
        'pending',
        now,
        now,
        1,
        'push',
        'evt',
        null
      );
      if (expires) {
        await setExpires(task_group_id, expires);
      }
      await db.fns.create_github_check(task_group_id, 'task', 'suite', 'run');
    };
    const expiresOf = async (db, task_group_id) => (await db.fns.get_github_build_2(task_group_id))[0]?.expires;
    const checksOf = async task_group_id =>
      helper.withDbClient(
        async c =>
          (await c.query('select count(*)::int n from github_checks where task_group_id = $1', [task_group_id])).rows[0]
            .n
      );

    setup(async () => {
      await helper.withDbClient(async c => {
        await c.query('delete from github_checks');
        await c.query('delete from task_groups');
      });
    });

    helper.dbTest('new builds get a short default expiry, only ever raised', async db => {
      await addBuild(db, 'tg');
      const expires = await expiresOf(db, 'tg');
      assert(expires > fromNow('23 hours') && expires < fromNow('25 hours'));

      const groupExpires = fromNow('30 days');
      await helper.withDbClient(c =>
        c.query("insert into task_groups (task_group_id, scheduler_id, expires) values ('tg', 's', $1)", [groupExpires])
      );
      await db.fns.refresh_github_build_expires('tg');
      assert.deepEqual(await expiresOf(db, 'tg'), groupExpires);

      await db.fns.set_github_build_expires('tg', fromNow('2 days'));
      assert.deepEqual(await expiresOf(db, 'tg'), groupExpires);
      const later = fromNow('60 days');
      await db.fns.set_github_build_expires('tg', later);
      assert.deepEqual(await expiresOf(db, 'tg'), later);
      // Queue's task group is authoritative
      await db.fns.refresh_github_build_expires('tg');
      assert.deepEqual(await expiresOf(db, 'tg'), groupExpires);
    });

    helper.dbTest('expire_github_builds deletes expired builds and their checks in batches', async db => {
      await addBuild(db, 'old1', fromNow('-2 days'));
      await addBuild(db, 'old2', fromNow('-1 day'));
      await addBuild(db, 'live', fromNow('1 day'));

      let [r] = await db.fns.expire_github_builds(new Date(), 1);
      assert.deepEqual([r.deleted_builds, r.deleted_checks], [1, 1]);
      assert.equal(await expiresOf(db, 'old1'), undefined);
      [r] = await db.fns.expire_github_builds(new Date(), 1);
      assert.deepEqual([r.deleted_builds, r.deleted_checks], [1, 1]);
      [r] = await db.fns.expire_github_builds(new Date(), 1);
      assert.deepEqual([r.deleted_builds, r.deleted_checks], [0, 0]);

      assert.equal(await checksOf('old2'), 0);
      assert.equal(await checksOf('live'), 1);
    });

    helper.dbTest('expire_github_build releases only an expired build', async db => {
      await addBuild(db, 'old', fromNow('-1 day'));
      await addBuild(db, 'live', fromNow('1 day'));

      assert.deepEqual(await db.fns.expire_github_build('live', new Date()), [{ expire_github_build: false }]);
      assert.deepEqual(await db.fns.expire_github_build('old', new Date()), [{ expire_github_build: true }]);
      assert.equal(await checksOf('old'), 0);
      assert.deepEqual(await db.fns.expire_github_build('old', new Date()), [{ expire_github_build: true }]);
    });

    helper.dbTest('expired builds are not listed, but can still be fetched by task group', async db => {
      await addBuild(db, 'old', fromNow('-1 day'));
      await addBuild(db, 'live', fromNow('1 day'));

      const listed = await db.fns.get_github_builds_2(null, null, 'org', 'repo', null, null);
      assert.deepEqual(
        listed.map(b => b.task_group_id),
        ['live']
      );
      const pending = await db.fns.get_pending_github_builds(null, null, 'org', 'repo', null, null);
      assert.deepEqual(
        pending.map(b => b.task_group_id),
        ['live']
      );
      assert.equal((await db.fns.get_github_build_2('old')).length, 1);
    });

    helper.dbTest('a build whose Queue task group was extended is refreshed, not deleted', async db => {
      const groupExpires = fromNow('30 days');
      await helper.withDbClient(c =>
        c.query(
          "insert into task_groups (task_group_id, scheduler_id, expires) values ('extended', 's', $1), ('ended', 's', $2)",
          [groupExpires, fromNow('-1 hour')]
        )
      );
      await addBuild(db, 'extended', fromNow('-1 day'));
      await addBuild(db, 'ended', fromNow('-1 day'));

      assert.deepEqual(await db.fns.expire_github_build('extended', new Date()), [{ expire_github_build: false }]);
      assert.deepEqual(await expiresOf(db, 'extended'), groupExpires);
      // the expired task group row still blocks reuse of its id in Queue
      assert.deepEqual(await db.fns.expire_github_build('ended', new Date()), [{ expire_github_build: false }]);

      await setExpires('extended', fromNow('-1 day'));
      let [r] = await db.fns.expire_github_builds(new Date(), 10);
      assert.deepEqual([r.deleted_builds, r.refreshed_builds, r.deleted_checks], [0, 1, 0]);
      assert.deepEqual(await expiresOf(db, 'extended'), groupExpires);

      // deleted only once Queue has removed the expired task group
      await helper.withDbClient(c => c.query("delete from task_groups where task_group_id = 'ended'"));
      [r] = await db.fns.expire_github_builds(new Date(), 10);
      assert.deepEqual([r.deleted_builds, r.refreshed_builds, r.deleted_checks], [1, 0, 1]);
      assert.equal(await expiresOf(db, 'ended'), undefined);
    });

    helper.dbTest('delete_github_build also deletes checks', async db => {
      await addBuild(db, 'tg');
      await db.fns.delete_github_build('tg');
      assert.equal(await checksOf('tg'), 0);
    });
  });
});
