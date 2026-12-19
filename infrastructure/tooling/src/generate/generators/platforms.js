import { loadPlatforms, genericWorkerBinary } from '../../utils/platforms.js';
import { modifyRepoFile } from '../../utils/index.js';

const SUPPORT_TIERS = 'ui/docs/reference/workers/generic-worker/support-tiers.mdx';

/**
 * Replace the text between `begin` and `end` (two marker lines that must each
 * appear exactly once in `content`) with `lines`.
 */
export const replaceSection = (content, begin, end, lines, file) => {
  const start = content.indexOf(`${begin}\n`);
  const stop = content.indexOf(`${end}\n`);
  if (start === -1 || stop < start || content.indexOf(begin, start + 1) !== -1) {
    throw new Error(`${file} must contain the lines "${begin}" and "${end}", once each and in that order`);
  }
  return `${content.slice(0, start + begin.length + 1)}${lines.map(l => `${l}\n`).join('')}${content.slice(stop)}`;
};

/** Rewrite the goreleaser targets (client-shell) from .platforms.yml's go-binaries. */
export const renderGoreleaser = (content, platforms) =>
  replaceSection(
    content,
    '      # BEGIN TARGETS: generated from .platforms.yml (go-binaries) by `pnpm generate`',
    '      # END TARGETS',
    platforms.goBinaries.map(({ os, arch }) => `      - ${os}_${arch}`),
    '.goreleaser.yaml'
  );

/** Rewrite the platform lists in support-tiers.mdx from .platforms.yml's generic-worker and catalina. */
export const renderSupportTiers = (content, platforms) => {
  const list = names => [...names.map(n => `  * ${n}`), ''];
  const tier = n => platforms.genericWorker.filter(p => p.tier === n).map(genericWorkerBinary);
  const catalina = platforms.catalina
    .filter(b => b.startsWith('generic-worker-'))
    .map(b => `${b}-darwin-amd64-catalina`);
  for (const [n, names] of [
    [1, tier(1)],
    [2, [...tier(2), ...catalina]],
  ]) {
    content = replaceSection(
      content,
      `{/* BEGIN TIER ${n} PLATFORMS: generated from .platforms.yml by \`pnpm generate\` */}`,
      `{/* END TIER ${n} PLATFORMS */}`,
      list(names),
      SUPPORT_TIERS
    );
  }
  return content;
};

export const tasks = [
  {
    title: 'Platforms',
    provides: ['target-platforms'],
    run: async (_requirements, utils) => {
      const platforms = loadPlatforms();
      utils.status({ message: '.goreleaser.yaml' });
      await modifyRepoFile('.goreleaser.yaml', content => renderGoreleaser(content, platforms));
      utils.status({ message: SUPPORT_TIERS });
      await modifyRepoFile(SUPPORT_TIERS, content => renderSupportTiers(content, platforms));
    },
  },
];
