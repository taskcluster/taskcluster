import fs from 'node:fs';
import path from 'node:path';
import { REPO_ROOT } from '../../utils/index.js';
import { loadPlatforms, osArch } from '../../utils/platforms.js';

const read = file => fs.readFileSync(path.join(REPO_ROOT, file), 'utf8');

const compare = (file, found, expected) => {
  const a = [...found].sort();
  const b = [...expected].sort();
  if (a.length !== b.length || a.some((v, i) => v !== b[i])) {
    throw new Error(`${file} builds [${a.join(', ')}] but .platforms.yml lists [${b.join(', ')}]`);
  }
};

// Until these build scripts read .platforms.yml themselves, check that their
// hard-coded platform lists match it.
export const tasks = [
  {
    title: 'Build scripts match .platforms.yml',
    requires: [],
    provides: [],
    run: async () => {
      const platforms = loadPlatforms();

      for (const file of [
        'tools/worker-runner/build.sh',
        'tools/livelog/build.sh',
        'tools/taskcluster-proxy/build.sh',
      ]) {
        const found = [...read(file).matchAll(/^[ \t]*build ([a-z0-9]+) ([a-z0-9]+)[ \t]*(?:#.*)?$/gm)].map(
          m => `${m[1]}-${m[2]}`
        );
        compare(file, found, platforms.goBinaries.map(osArch));
      }

      // only the literal `install <engine> <os> <arch>` lines of the -a (all platforms) branch
      const gw = 'workers/generic-worker/build.sh';
      const allPlatforms = /^if \$\{ALL_PLATFORMS\}; then\n([\s\S]*?)^else$/m.exec(read(gw));
      if (!allPlatforms) {
        throw new Error(`${gw}: cannot find the ALL_PLATFORMS branch`);
      }
      const found = [
        ...allPlatforms[1].matchAll(/^[ \t]*install +([a-z0-9]+) +([a-z0-9]+) +([a-z0-9]+)[ \t]*(?:#.*)?$/gm),
      ].map(m => `${m[1]}-${m[2]}-${m[3]}`);
      compare(
        gw,
        found,
        platforms.genericWorker.map(p => `${p.engine}-${osArch(p)}`)
      );

      const catalina = 'taskcluster/scripts/release/catalina/build.sh';
      compare(
        catalina,
        [...read(catalina).matchAll(/^build ([a-z0-9-]+) /gm)].map(m => m[1]),
        platforms.catalina
      );
    },
  },
];
