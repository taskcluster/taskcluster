import assert from 'node:assert';
import path from 'node:path';
import fs from 'node:fs';
import { REPO_ROOT } from '../../utils/index.js';

export const tasks = [
  {
    title: 'Node and pnpm versions match',
    requires: [],
    provides: [],
    run: async () => {
      const packageJsonFile = path.join(REPO_ROOT, 'package.json');
      const uiPackageJsonFile = path.join(REPO_ROOT, 'ui/package.json');
      const packageJson = JSON.parse(fs.readFileSync(packageJsonFile, 'utf8'));
      const uiPackageJson = JSON.parse(fs.readFileSync(uiPackageJsonFile, 'utf8'));

      assert.equal(packageJson.engines.node, uiPackageJson.engines.node);
      assert.equal(packageJson.packageManager, uiPackageJson.packageManager);

      // Both Docker stages install pnpm without the Corepack integrity hash.
      const [pnpm] = packageJson.packageManager.split('+');
      const dockerfile = fs.readFileSync(path.join(REPO_ROOT, 'Dockerfile'), 'utf8');
      assert.deepStrictEqual(dockerfile.match(/pnpm@[^\s]+/g), [pnpm, pnpm]);
    },
  },
];
