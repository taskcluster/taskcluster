import assert from 'node:assert';
import { nodeChangelogBody, resolveNodeVersion } from '../src/upgrade/index.js';

suite('upgrade', () => {
  test('normalizes explicit Node.js versions', async () => {
    assert.equal(await resolveNodeVersion('v26.14.0'), '26.14.0');
    await assert.rejects(() => resolveNodeVersion('26.14'), /invalid Node\.js version/i);
  });

  suite('changelog bodies', () => {
    const header = 'audience: general\nlevel: patch\n---\n';

    test('node only', () => {
      assert.equal(nodeChangelogBody({ targetNode: '26.14.0' }), `${header}Upgrades to Node.js v26.14.0.\n`);
    });
  });
});
