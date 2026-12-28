import assert from 'node:assert';
import debugFactory from 'debug';
const debug = debugFactory('test:static-clients');
import helper from './helper.js';
import assume from 'assume';
import taskcluster from '@taskcluster/client';
import testing from '@taskcluster/lib-testing';
import { getStaticAccessTokens, syncStaticClients } from '../src/static-clients.js';

helper.secrets.mockSuite(testing.suiteName(), ['gcp'], (mock, skipping) => {
  helper.withDb(mock, skipping);
  helper.withCfg(skipping);

  const OLD_ROOT_TOKEN = 'old-root-token-1234567890';
  suiteSetup(() => {
    if (skipping()) {
      return;
    }
    helper.load.cfg(
      'app.staticClients',
      helper.cfg.app.staticClients.map(c =>
        c.clientId === 'static/taskcluster/root' ? { ...c, additionalAccessTokens: [OLD_ROOT_TOKEN] } : c
      )
    );
  });

  helper.withPulse(skipping);
  helper.withServers(skipping);

  test('static/taskcluster/root exists', async () => {
    await helper.apiClient.client('static/taskcluster/root');
  });

  test('static/taskcluster/test-static-client does not exist', async () => {
    try {
      await helper.apiClient.client('static/taskcluster/test-static-client');
      assert(false, 'expected an error');
    } catch (err) {
      assume(err.code).equals('ResourceNotFound');
    }
  });

  test('other clients can be created and removed', async () => {
    debug('test that we can create static clients');
    await syncStaticClients(helper.db, [
      ...helper.cfg.app.staticClients,
      {
        clientId: 'static/mystuff/foo',
        accessToken: 'test-secret-12345678910',
        description: 'Just testing, you should never see this in production!!!',
        scopes: ['dummy-scope:bar:foo'],
      },
    ]);

    debug('test that static client was created');
    const c = await helper.apiClient.client('static/mystuff/foo');
    assume(c.clientId).equals('static/mystuff/foo');
    assume(c.scopes).includes('dummy-scope:bar:foo');

    debug('test that we delete the static client again');
    await syncStaticClients(helper.db, helper.cfg.app.staticClients);
    try {
      await helper.apiClient.client('static/mystuff/foo');
      assert(false, 'expected an error');
    } catch (err) {
      assume(err.code).equals('ResourceNotFound');
    }
  });

  test('adding scopes for a static/taskcluster client is an error', async () => {
    await assert.rejects(
      () =>
        syncStaticClients(helper.db, [
          ...helper.cfg.app.staticClients.filter(({ clientId }) => clientId !== 'static/taskcluster/queue'),
          {
            clientId: 'static/taskcluster/queue',
            accessToken: 'test-secret-12345678910',
            description: 'testing',
            scopes: ['new-queue-scope'],
          },
        ]),
      /not allowed/
    );
  });

  test('omitting a static/taskcluster client is an error', async () => {
    await assert.rejects(
      () =>
        syncStaticClients(
          helper.db,
          helper.cfg.app.staticClients.filter(({ clientId }) => clientId !== 'static/taskcluster/queue')
        ),
      /missing clients/
    );
  });

  test('adding extra static/taskcluster clients is an error', async () => {
    await assert.rejects(
      () =>
        syncStaticClients(helper.db, [
          ...helper.cfg.app.staticClients,
          {
            clientId: 'static/taskcluster/newthing',
            accessToken: 'test-secret-12345678910',
            description: 'testing',
          },
        ]),
      /extra clients/
    );
  });

  suite('additionalAccessTokens', () => {
    const NEW = 'new-secret-1234567890123';
    const OLD = 'old-secret-1234567890123';

    const withTokens = (accessToken, additionalAccessTokens) => [
      ...helper.cfg.app.staticClients,
      { clientId: 'static/mystuff/foo', accessToken, additionalAccessTokens, description: 'testing', scopes: [] },
    ];

    test('only accessToken is written to the database', async () => {
      await syncStaticClients(helper.db, withTokens(NEW, [OLD]));
      const [row] = await helper.db.fns.get_client('static/mystuff/foo');
      assert.equal(helper.db.decrypt({ value: row.encrypted_access_token }).toString('utf8'), NEW);
    });

    for (const [name, tokens, error] of [
      ['not an array', OLD, /to be an array/],
      ['non-string', [1234], /to be a string/],
      ['too short', ['short'], /at least 22/],
      ['too long', ['x'.repeat(67)], /at most 66/],
      ['duplicates', [OLD, OLD], /duplicates/],
      ['same as accessToken', [NEW], /duplicates/],
    ]) {
      test(`invalid: ${name}`, async () => {
        await assert.rejects(() => syncStaticClients(helper.db, withTokens(NEW, tokens)), error);
      });
    }

    test('getStaticAccessTokens', () => {
      const tokens = getStaticAccessTokens([
        { clientId: 'static/a', accessToken: 'a1', additionalAccessTokens: ['a2', 'a3'] },
        { clientId: 'static/b', accessToken: 'b1' },
        { clientId: 'static/b', accessToken: 'ignored' },
      ]);
      assert.deepStrictEqual(tokens.get('static/a'), ['a1', 'a2', 'a3']);
      assert.deepStrictEqual(tokens.get('static/b'), ['b1']);
    });
  });

  test('the service validates static clients against its configuration, not the database', async () => {
    const root = helper.cfg.app.staticClients.find(({ clientId }) => clientId === 'static/taskcluster/root');
    // as if a pod with a different configuration had started
    await syncStaticClients(
      helper.db,
      helper.cfg.app.staticClients.map(c => (c === root ? { ...c, accessToken: 'some-other-pods-access-token' } : c))
    );
    await (await helper.load('resolver')).reload();

    // helper.apiClient uses the configured root access token
    await helper.apiClient.client('static/taskcluster/root');
  });

  test('the service accepts additional access tokens', async () => {
    const root = { clientId: 'static/taskcluster/root', accessToken: OLD_ROOT_TOKEN };
    const temporary = {
      scopes: ['auth:get-client:*'],
      start: new Date(),
      expiry: taskcluster.fromNow('1 hour'),
      credentials: root,
    };

    for (const credentials of [
      root,
      taskcluster.createTemporaryCredentials(temporary),
      taskcluster.createTemporaryCredentials({ ...temporary, clientId: 'my-task' }),
    ]) {
      const client = new helper.AuthClient({ credentials, rootUrl: helper.rootUrl, retries: 0 });
      await client.client('static/taskcluster/root');

      const res = await fetch(client.buildSignedUrl(client.client, 'static/taskcluster/root'));
      assert.equal(res.status, 200);
    }

    const wrong = new helper.AuthClient({
      credentials: { ...root, accessToken: 'wrong-token-12345678901234' },
      rootUrl: helper.rootUrl,
      retries: 0,
    });
    await assert.rejects(() => wrong.client('static/taskcluster/root'), /Bad mac/);
  });
});
