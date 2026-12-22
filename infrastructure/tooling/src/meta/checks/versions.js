import assert from 'node:assert';
import { readRepoJSON, readRepoFile, readPnpmLockVersion } from '../../utils/index.js';

export const tasks = [
  {
    title: 'Node and pnpm versions match',
    requires: [],
    provides: [],
    run: async () => {
      const packageJson = await readRepoJSON('package.json');
      const uiPackageJson = await readRepoJSON('ui/package.json');

      assert.equal(packageJson.engines.node, uiPackageJson.engines.node);
      assert.equal(packageJson.packageManager, uiPackageJson.packageManager);

      const version = (await readRepoFile('.pnpm-version')).trim();
      assert.equal(packageJson.packageManager, `pnpm@${version}`);
      for (const file of ['pnpm-lock.yaml', 'ui/pnpm-lock.yaml']) {
        assert.equal(await readPnpmLockVersion(file), version, file);
      }
    },
  },
];
