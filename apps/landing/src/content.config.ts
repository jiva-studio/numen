import { defineCollection } from 'astro:content'
import { glob } from 'astro/loaders'
import { z } from 'astro/zod'
import { readRegistry } from './components/plugins/registry'

/**
 * The plugins of the registry, one entry per plugin id. The README is rendered as the entry's
 * content and each release note as `notesHtml`, with Astro's own Markdown processor;
 * `featuredRank` is the plugin's place in the registry's featured list, or null.
 */
const plugins = defineCollection({
  loader: {
    name: 'numen-plugin-registry',
    load: async (context) => {
      const { store, logger } = context
      const registry = await readRegistry()
      store.clear()
      for (const plugin of registry.plugins) {
        const changelog = await Promise.all(
          plugin.changelog.map(async (change) => ({
            ...change,
            notesHtml: change.notes ? (await context.renderMarkdown(change.notes)).html : null,
          })),
        )
        const rank = registry.featured.indexOf(plugin.id)
        const data = { ...plugin, changelog, featuredRank: rank === -1 ? null : rank }
        if (plugin.readme) {
          const rendered = await context.renderMarkdown(plugin.readme.text)
          store.set({ id: plugin.id, data, rendered })
        } else {
          store.set({ id: plugin.id, data })
        }
      }
      logger.info(
        `${registry.plugins.length} plugins, registry ${registry.contentHash.slice(0, 12)}`,
      )
    },
  },
})

/**
 * The legal documents of the repository root `legal/`: a document at `legal/<name>.md` is the page
 * `/<name>`, and one at `legal/<product>/<name>.md` is the page `/<product>/<name>`.
 */
const legal = defineCollection({
  loader: glob({ pattern: '**/*.md', base: '../../legal' }),
  schema: z.object({ title: z.string(), updated: z.string() }),
})

/**
 * Blog articles stored under `src/content/blog/`: published entries render at `/blog/<slug>` and
 * appear in `/blog` and `/blog/rss.xml`.
 */
const blog = defineCollection({
  loader: glob({ pattern: '**/*.{md,mdx}', base: './src/content/blog' }),
  schema: z.object({
    title: z.string(),
    description: z.string(),
    publishedAt: z.coerce.date(),
    updatedAt: z.coerce.date().optional(),
    author: z.string().default('Jiva Studio'),
    tags: z.array(z.string()).default([]),
    draft: z.boolean().default(false),
    video: z.object({
      title: z.string(),
      src: z.string().startsWith('/blog/').or(z.string().startsWith('https://dl.numen.md/promo/')),
      poster: z.string().startsWith('/blog/').or(z.string().startsWith('https://dl.numen.md/promo/')),
      captions: z.string().startsWith('/blog/'),
      duration: z.number().positive(),
    }).optional(),
  }),
})

export const collections = { plugins, legal, blog }
