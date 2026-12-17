import path from 'node:path';
import { ensureTask, execCommand, REPO_ROOT } from '../../utils/index.js';
import { clientShellArchive, loadPlatforms } from '../../utils/platforms.js';

export default ({ tasks }) => {
  ensureTask(tasks, {
    title: 'Build client-shell artifacts',
    requires: ['clean-artifacts-dir'],
    provides: ['client-shell-artifacts'],
    run: async (requirements, utils) => {
      const artifactsDir = requirements['clean-artifacts-dir'];
      // Local builds never publish anything (no Homebrew tap push, no release);
      // the release graph's taskcluster/scripts/release/build-binaries.sh builds
      // the release binaries. goreleaser's cask pipe publishes whenever publish
      // is not skipped, even with `release.disable: true`, so always pass
      // --snapshot. It also skips goreleaser's tag and dirty-tree checks, so
      // `--push` works on any commit.
      const goreleaserCmd = ['go', 'tool', 'goreleaser', 'release', '--clean', '--snapshot'];

      await execCommand({
        dir: REPO_ROOT,
        command: goreleaserCmd,
        utils,
      });

      const artifacts = loadPlatforms().goBinaries.map(clientShellArchive);
      await execCommand({
        dir: path.join(REPO_ROOT, 'dist'),
        command: ['mv', ...artifacts, artifactsDir],
        utils,
      });

      return {
        'client-shell-artifacts': artifacts,
      };
    },
  });

  ensureTask(tasks, {
    title: 'Clients Complete',
    requires: ['client-shell-artifacts'],
    provides: ['target-client-shell'],
    run: async (requirements, _utils) => {
      const artifactsDir = requirements['clean-artifacts-dir'];
      return {
        'target-client-shell': [
          'Client-Shell artifacts:',
          ...requirements['client-shell-artifacts'].map(a => ` - ${artifactsDir}/${a}`),
        ].join('\n'),
      };
    },
  });
};
