import { resolve } from 'node:path'
import sitemap from '@astrojs/sitemap'
import { defineConfig, envField } from 'astro/config'
import seller from './seller.json' with { type: 'json' }
import { IN_APP_DOCUMENTS } from './src/plugins/in-app-documents.mjs'
import { rehypePlugins } from './src/plugins/markdown.mjs'
import { remarkSeller } from './src/plugins/remark-seller.mjs'

const root = resolve(import.meta.dirname, '../..')

const UNLISTED_PAGES = new Set([
  '/pro/checkout/',
  '/pro/key/',
  ...IN_APP_DOCUMENTS.map((id) => `/in-app/${id}/`),
])

/**
 * Static output: the whole site is files, and the page has nothing to ask a
 * server at the moment it is read.
 *
 * `site` is where those files are published, and canonical URLs are built
 * from it. Every page is a folder with an `index.html` and its address ends
 * in a slash: links, canonical URLs and the sitemap use that one form.
 *
 * The sitemap lists every page except those of a single purchase and the legal
 * pages the phone opens, which are not indexed.
 *
 * Markdown is sanitized because the plugin catalog renders the READMEs and
 * release notes of plugins published outside this repository.
 *
 * The Numen Sync checkout needs the Paddle environment, its client token and
 * the account server. They have no defaults: a build without one of them fails.
 */
export default defineConfig({
  site: 'https://numen.md',
  trailingSlash: 'always',
  build: { format: 'directory' },
  integrations: [sitemap({ filter: (page) => !UNLISTED_PAGES.has(new URL(page).pathname) })],
  env: {
    schema: {
      PUBLIC_PADDLE_ENVIRONMENT: envField.enum({ context: 'client', access: 'public', values: ['sandbox', 'production'] }),
      PUBLIC_PADDLE_CLIENT_TOKEN: envField.string({ context: 'client', access: 'public' }),
      PUBLIC_ACCOUNT_SERVER_URL: envField.string({ context: 'client', access: 'public', url: true }),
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
