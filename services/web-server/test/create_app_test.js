import assert from 'node:assert/strict';
import { once } from 'node:events';
import request from 'superagent';
import testing from '@taskcluster/lib-testing';
import createApp from '../src/servers/createApp.js';

suite(testing.suiteName(), () => {
  let server;
  let url;
  let errors;

  suiteSetup(async () => {
    const app = await createApp({
      cfg: {
        server: { trustProxy: false, allowedCORSOrigins: [] },
        login: { sessionSecret: 'test-session-secret', registeredClients: [] },
        app: { publicUrl: 'http://localhost' },
      },
      strategies: {},
      auth: {},
      db: {},
      monitor: { reportError: error => errors.push(error) },
      api: {
        express(app) {
          app.get('/test/error', () => {
            const error = new SyntaxError('Internal details');
            error.status = 400;
            throw error;
          });
        },
      },
    });
    server = app.listen(0, '127.0.0.1');
    await once(server, 'listening');
    url = `http://127.0.0.1:${server.address().port}`;
  });

  setup(() => {
    errors = [];
  });

  suiteTeardown(async () => {
    await new Promise(resolve => server.close(resolve));
  });

  for (const body of ['grant_type=authorization_code&code=test-secret', '{"code":', '"test-secret"']) {
    test(`rejects malformed JSON: ${body}`, async () => {
      const res = await request
        .post(`${url}/login/oauth/token`)
        .type('json')
        .send(body)
        .ok(() => true);

      assert.equal(errors.length, 1);
      assert.equal(errors[0].type, 'entity.parse.failed');
      assert.equal(errors[0].status, 400);
      assert.equal(res.status, 400);
      assert.deepEqual(res.body, { name: 'SyntaxError', code: 400, message: 'Invalid JSON' });
    });
  }

  test('keeps oversized JSON at 413', async () => {
    const res = await request
      .post(`${url}/login/oauth/token`)
      .send({ code: 'x'.repeat(102400) })
      .ok(() => true);

    assert.equal(res.status, 413);
    assert.deepEqual(res.body, { name: 'PayloadTooLargeError', code: 413, message: 'Payload too large' });
    assert.equal(errors.length, 1);
  });

  test('accepts valid JSON and still requires authentication', async () => {
    const res = await request
      .post(`${url}/login/credentials`)
      .send({})
      .ok(() => true);

    assert.equal(res.status, 401);
    assert.equal(res.body.code, 'Unauthorized');
    assert.equal(errors.length, 0);
  });

  test('keeps internal syntax errors at 500 without exposing details', async () => {
    const res = await request.get(`${url}/test/error`).ok(() => true);

    assert.equal(res.status, 500);
    assert.deepEqual(res.body, { name: 'SyntaxError' });
    assert.equal(errors.length, 1);
  });
});
