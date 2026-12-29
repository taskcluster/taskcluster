import fs from 'node:fs';
import path from 'node:path';
import * as yaml from 'js-yaml';
import { REPO_ROOT } from './repo.js';

export const PLATFORMS_FILE = path.join(REPO_ROOT, '.platforms.yml');

const WORD = '[a-z0-9]+';
const OS_ARCH = new RegExp(`^(${WORD})/(${WORD})$`);
const ENGINE_OS_ARCH = new RegExp(`^(${WORD})/(${WORD})/(${WORD})$`);

const fail = (file, msg) => {
  throw new Error(`${file}: ${msg}`);
};

const checkMapping = (file, where, obj) => {
  if (!obj || typeof obj !== 'object' || Array.isArray(obj)) {
    fail(file, `${where} must be a mapping`);
  }
};

const checkKeys = (file, where, obj, allowed) => {
  checkMapping(file, where, obj);
  const unknown = Object.keys(obj).filter(k => !allowed.includes(k));
  if (unknown.length) {
    fail(file, `${where} has unknown keys: ${unknown.join(', ')}`);
  }
};

const checkUnique = (file, where, names) => {
  const dups = names.filter((n, i) => names.indexOf(n) !== i);
  if (dups.length) {
    fail(file, `${where} has duplicates: ${dups.join(', ')}`);
  }
};

/**
 * Parse the contents of .platforms.yml into
 *
 *   {
 *     goBinaries: [{ os, arch }],
 *     genericWorker: [{ engine, os, arch, tier, pool }],  // pool only for tier 1
 *     catalina: ['generic-worker-multiuser', ...],
 *   }
 *
 * keeping the order of the file, and throw if it is malformed.
 */
export const parsePlatforms = (text, file = '.platforms.yml') => {
  const data = yaml.load(text);
  checkKeys(file, 'top level', data, ['go-binaries', 'generic-worker', 'catalina']);

  const goBinaries = data['go-binaries'];
  if (!Array.isArray(goBinaries) || !goBinaries.length) {
    fail(file, 'go-binaries must be a non-empty list');
  }
  checkUnique(file, 'go-binaries', goBinaries);
  const parsedGoBinaries = goBinaries.map(p => {
    const m = OS_ARCH.exec(p);
    if (!m) {
      fail(file, `go-binaries: ${JSON.stringify(p)} is not os/arch`);
    }
    return { os: m[1], arch: m[2] };
  });

  checkMapping(file, 'generic-worker', data['generic-worker']);
  const parsedGenericWorker = Object.entries(data['generic-worker']).map(([p, entry]) => {
    const m = ENGINE_OS_ARCH.exec(p);
    if (!m) {
      fail(file, `generic-worker: ${JSON.stringify(p)} is not engine/os/arch`);
    }
    checkKeys(file, `generic-worker ${p}`, entry, ['tier', 'pool']);
    const { tier, pool } = entry;
    if (tier !== 1 && tier !== 2) {
      fail(file, `generic-worker ${p}: tier must be 1 or 2`);
    }
    if (tier === 1 && (typeof pool !== 'string' || !pool)) {
      fail(file, `generic-worker ${p}: tier 1 needs the CI worker pool it is tested on`);
    }
    if (tier === 2 && pool !== undefined) {
      fail(file, `generic-worker ${p}: tier 2 is not tested, so has no pool`);
    }
    return { engine: m[1], os: m[2], arch: m[3], tier, ...(pool ? { pool } : {}) };
  });
  if (!parsedGenericWorker.length) {
    fail(file, 'generic-worker must not be empty');
  }

  const catalina = data.catalina;
  if (!Array.isArray(catalina) || !catalina.every(b => typeof b === 'string' && /^[a-z0-9-]+$/.test(b))) {
    fail(file, 'catalina must be a list of binary names');
  }
  checkUnique(file, 'catalina', catalina);

  return { goBinaries: parsedGoBinaries, genericWorker: parsedGenericWorker, catalina };
};

/** Read and parse .platforms.yml (see parsePlatforms). */
export const loadPlatforms = (file = PLATFORMS_FILE) => parsePlatforms(fs.readFileSync(file, 'utf8'), file);

/** `os-arch`, as used in release asset names. */
export const osArch = ({ os, arch }) => `${os}-${arch}`;

/** Name of a generic-worker release binary, e.g. generic-worker-multiuser-linux-amd64. */
export const genericWorkerBinary = p => `generic-worker-${p.engine}-${osArch(p)}`;

/** Name of the client-shell release archive for a platform (goreleaser's naming). */
export const clientShellArchive = p => `taskcluster-${osArch(p)}.${p.os === 'windows' ? 'zip' : 'tar.gz'}`;
