import { resolve } from 'node:path'
import { defineConfig, envField } from 'astro/config'
import seller from './seller.json' with { type: 'json' }
import { rehypePlugins } from './src/plugins/markdown.mjs'
import { remarkSeller } from './src/plugins/remark-seller.mjs'

const root = resolve(import.meta.dirname, '../..')

/**
 * Static output: the whole site is files, and the page has nothing to ask a
 * server at the moment it is read.
 *
 * `site` is where those files are published, and canonical URLs are built
 * from it.
 *
 * Markdown is sanitized because the plugin catalog renders the READMEs and
 * release notes of plugins published outside this repository.
 *
 * The Numen Sync checkout needs the Paddle environment, its client token and
 * the sync server. They have no defaults: a build without one of them fails.
 */
export default defineConfig({
  site: 'https://numen.md',
  env: {
    schema: {
      PUBLIC_PADDLE_ENVIRONMENT: envField.enum({ context: 'client', access: 'public', values: ['sandbox', 'production'] }),
      PUBLIC_PADDLE_CLIENT_TOKEN: envField.string({ context: 'client', access: 'public' }),
      PUBLIC_SYNC_SERVER_URL: envField.string({ context: 'client', access: 'public', url: true }),
    },
  },
  markdown: {
    remarkPlugins: [remarkSeller(seller)],
    rehypePlugins,
  },
  vite: {
    resolve: {
      alias: {
        '@numen/ui/styles.css': resolve(root, 'libs/ui/components/dist/numen-ui.css'),
      },
    },
  },
})
