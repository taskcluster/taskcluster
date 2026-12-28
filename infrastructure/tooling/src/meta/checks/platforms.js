import fs from 'node:fs';
import path from 'node:path';
import { REPO_ROOT } from '../../utils/index.js';
import { loadPlatforms } from '../../utils/platforms.js';

const read = file => fs.readFileSync(path.join(REPO_ROOT, file), 'utf8');

const compare = (file, found, expected) => {
  const a = [...found].sort();
  const b = [...expected].sort();
  if (a.length !== b.length || a.some((v, i) => v !== b[i])) {
    throw new Error(`${file} builds [${a.join(', ')}] but .platforms.yml lists [${b.join(', ')}]`);
  }
};

// The other build scripts read .platforms.yml themselves.
export const tasks = [
  {
    title: 'Catalina build script matches .platforms.yml',
    requires: [],
    provides: [],
    run: async () => {
      const catalina = 'taskcluster/scripts/release/catalina/build.sh';
      compare(
        catalina,
        [...read(catalina).matchAll(/^build ([a-z0-9-]+) /gm)].map(m => m[1]),
        loadPlatforms().catalina
      );
    },
  },
];
