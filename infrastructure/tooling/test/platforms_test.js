import assert from 'node:assert';
import fs from 'node:fs';
import path from 'node:path';
import * as yaml from 'js-yaml';
import { REPO_ROOT } from '../src/utils/repo.js';
import { loadPlatforms, parsePlatforms } from '../src/utils/platforms.js';
import { renderGoreleaser, renderSupportTiers } from '../src/generate/generators/platforms.js';

const VALID = `
go-binaries: [linux/amd64, windows/arm64]
generic-worker:
  multiuser/linux/amd64: {tier: 1, pool: some-pool}
  insecure/darwin/arm64: {tier: 2}
catalina: [generic-worker-multiuser, livelog]
`;

const replaceIn = (text, from, to) => {
  assert(text.includes(from));
  return text.replace(from, to);
};

suite('.platforms.yml', () => {
  test('parses entries in file order', () => {
    assert.deepStrictEqual(parsePlatforms(VALID), {
      goBinaries: [
        { os: 'linux', arch: 'amd64' },
        { os: 'windows', arch: 'arm64' },
      ],
      genericWorker: [
        { engine: 'multiuser', os: 'linux', arch: 'amd64', tier: 1, pool: 'some-pool' },
        { engine: 'insecure', os: 'darwin', arch: 'arm64', tier: 2 },
      ],
      catalina: ['generic-worker-multiuser', 'livelog'],
    });
  });

  for (const [name, from, to, error] of [
    ['unknown top-level key', 'catalina:', 'freebsd: []\ncatalina:', /unknown keys: freebsd/],
    ['bad platform', 'linux/amd64,', 'linux-amd64,', /"linux-amd64" is not os\/arch/],
    ['duplicate platform', 'windows/arm64]', 'linux/amd64]', /duplicates: linux\/amd64/],
    ['generic-worker without engine', 'insecure/darwin/arm64', 'darwin/arm64', /is not engine\/os\/arch/],
    ['bad tier', '{tier: 2}', '{tier: 3}', /tier must be 1 or 2/],
    ['tier 1 without pool', '{tier: 1, pool: some-pool}', '{tier: 1}', /tier 1 needs the CI worker pool/],
    ['tier 2 with pool', '{tier: 2}', '{tier: 2, pool: p}', /tier 2 is not tested/],
    ['unknown entry key', '{tier: 2}', '{tier: 2, arch: x}', /unknown keys: arch/],
  ]) {
    test(`rejects ${name}`, () => {
      assert.throws(() => parsePlatforms(replaceIn(VALID, from, to)), error);
    });
  }

  test('the repository file is valid and its CI pools exist', () => {
    const platforms = loadPlatforms();
    const config = yaml.load(fs.readFileSync(path.join(REPO_ROOT, 'taskcluster/config.yml'), 'utf8'));
    for (const { pool } of platforms.genericWorker.filter(p => p.pool)) {
      assert(config.workers.aliases[pool], `pool ${pool} is not a worker alias in taskcluster/config.yml`);
    }
  });

  test('renders goreleaser targets between the markers only', () => {
    const before = [
      'targets:',
      '      # BEGIN TARGETS: generated from .platforms.yml (go-binaries) by `pnpm generate`',
      '      - old_one',
      '      # END TARGETS',
      'after',
      '',
    ].join('\n');
    assert.strictEqual(
      renderGoreleaser(before, parsePlatforms(VALID)),
      before.replace('      - old_one\n', '      - linux_amd64\n      - windows_arm64\n')
    );
    assert.throws(() => renderGoreleaser('no markers\n', parsePlatforms(VALID)), /must contain the lines/);
  });

  test('renders support tiers, with generic-worker catalina builds in tier 2', () => {
    const section = n =>
      `{/* BEGIN TIER ${n} PLATFORMS: generated from .platforms.yml by \`pnpm generate\` */}\nold\n{/* END TIER ${n} PLATFORMS */}\n`;
    const out = renderSupportTiers(`intro\n${section(1)}prose\n${section(2)}outro\n`, parsePlatforms(VALID));
    assert.strictEqual(
      out,
      [
        'intro',
        section(1).replace('old\n', '  * generic-worker-multiuser-linux-amd64\n\n').trimEnd(),
        'prose',
        section(2)
          .replace(
            'old\n',
            '  * generic-worker-insecure-darwin-arm64\n  * generic-worker-multiuser-darwin-amd64-catalina\n\n'
          )
          .trimEnd(),
        'outro',
        '',
      ].join('\n')
    );
  });
});
