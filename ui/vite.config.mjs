import { readFile } from 'node:fs/promises';
import { resolve } from 'node:path';
import { compile } from '@mdx-js/mdx';
import { defineConfig } from 'vitest/config';
import react from '@vitejs/plugin-react';
import mdx from '@mdx-js/rollup';
import { nodePolyfills } from 'vite-plugin-node-polyfills';
import remarkGfm from 'remark-gfm';
import { renderEnvJs } from './generate-env-js.js';

const port = Number(process.env.PORT) || 5080;
const proxyTarget = process.env.TASKCLUSTER_ROOT_URL || 'http://localhost:3050';
const dir = import.meta.dirname;

// Pulse subscriptions are served from a dedicated websocket host in production
const subscriptionTarget = (
  process.env.SUBSCRIPTION_PROXY_TARGET || proxyTarget
).replace(/^http(s)?:/, 'ws$1:');

const envJs = () => ({
  name: 'env-js',
  transformIndexHtml: () => [
    {
      tag: 'script',
      attrs: { src: '/static/env.js' },
      injectTo: 'body-prepend',
    },
  ],
  configureServer(server) {
    server.middlewares.use('/static/env.js', (_req, res) => {
      res.setHeader('Content-Type', 'application/javascript');
      res.end(renderEnvJs());
    });
  },
  generateBundle() {
    if (process.env.GENERATE_ENV_JS) {
      this.emitFile({
        type: 'asset',
        fileName: 'static/env.js',
        source: renderEnvJs(),
      });
    }
  },
});

const contributorsrcJson = () => ({
  name: 'all-contributorsrc-json',
  enforce: 'pre',
  transform(code, id) {
    if (id.endsWith('.all-contributorsrc')) {
      return { code: `export default ${code}`, map: null };
    }
  },
});

const stripFrontmatter = () => ({
  name: 'mdx-strip-frontmatter',
  enforce: 'pre',
  transform(code, id) {
    if (id.endsWith('.mdx')) {
      return { code: code.replace(/^---\r?\n[\s\S]*?\r?\n---\r?\n/, ''), map: null };
    }
  },
});

const mdxOptions = {
  providerImportSource: '@mdx-js/react',
  remarkPlugins: [remarkGfm],
};

// Exposes reference docs as `virtual:reference-descriptions`
const referenceDescriptions = () => {
  const indexId = 'virtual:reference-descriptions';
  const prefix = '\0reference-description:';
  const referencesPath = resolve(dir, '../generated/references.json');
  const readDescriptions = async () =>
    JSON.parse(await readFile(referencesPath, 'utf8'))
      .filter(
        ({ filename, content }) =>
          filename.startsWith('references/') && content.description
      )
      .map(({ filename, content }) => [filename, content.description]);

  return {
    name: 'reference-descriptions',
    resolveId(id) {
      if (id === indexId) {
        return `\0${indexId}`;
      }

      if (id.startsWith(prefix)) {
        return id;
      }
    },
    async load(id) {
      if (id === `\0${indexId}`) {
        this.addWatchFile(referencesPath);
        const descriptions = await readDescriptions();

        return [
          ...descriptions.map((_, i) => `import D${i} from '${prefix}${i}';`),
          `export default {${descriptions
            .map(([filename], i) => `${JSON.stringify(filename)}: D${i}`)
            .join(', ')}};`,
        ].join('\n');
      }

      if (id.startsWith(prefix)) {
        this.addWatchFile(referencesPath);
        const descriptions = await readDescriptions();
        const [, description] = descriptions[Number(id.slice(prefix.length))];

        return String(await compile(description, mdxOptions));
      }
    },
  };
};

const docsHtmlFallback = () => ({
  name: 'docs-html-fallback',
  configureServer(server) {
    server.middlewares.use((req, _res, next) => {
      if (req.method === 'GET' || req.method === 'HEAD') {
        const path = (req.url || '').split('?')[0];

        if (
          (req.headers.accept || '').includes('text/html') &&
          /^\/docs(\/|$)/.test(path)
        ) {
          req.url = '/docs.html';
        }
      }

      next();
    });
  },
});

const proxy = target => ({ target, changeOrigin: true });

export default defineConfig(() => ({
  root: dir,
  resolve: {
    alias: {
      '@taskcluster/ui': resolve(dir, 'src'),
    },
    extensions: ['.mjs', '.tsx', '.ts', '.jsx', '.js', '.json'],
    dedupe: ['react', 'react-dom'],
  },
  oxc: {
    decorator: { legacy: true },
  },
  plugins: [
    docsHtmlFallback(),
    contributorsrcJson(),
    stripFrontmatter(),
    {
      enforce: 'pre',
      ...mdx({ ...mdxOptions, mdExtensions: [] }),
    },
    referenceDescriptions(),
    react(),
    nodePolyfills({ globals: { Buffer: true, global: true, process: true } }),
    envJs(),
  ],
  server: {
    port,
    allowedHosts: true,
    // ui/pnpm-workspace.yaml makes vite treat ui/ as the workspace root, but
    // the UI imports files from the repository root, such as CHANGELOG.md
    fs: { allow: [resolve(dir, '..')] },
    proxy: {
      '/login': proxy(proxyTarget),
      '/schemas': proxy(proxyTarget),
      '/references': proxy(proxyTarget),
      '/api/web-server': proxy(proxyTarget),
      '/subscription': {
        target: subscriptionTarget,
        ws: true,
        changeOrigin: true,
      },
    },
  },
  build: {
    outDir: 'build',
    assetsInlineLimit: 8192,
    rollupOptions: {
      input: {
        index: resolve(dir, 'index.html'),
        docs: resolve(dir, 'docs.html'),
      },
    },
  },
  test: {
    globals: true,
    environment: 'jsdom',
    setupFiles: resolve(dir, 'vitest.setup.js'),
    include: ['src/**/*.test.{js,jsx,ts,tsx}'],
  },
}));
