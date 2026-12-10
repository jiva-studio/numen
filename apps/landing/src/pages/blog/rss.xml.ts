import type { APIRoute } from 'astro'
import { buildRssXml } from '../../components/blog/feed'
import { listPublishedPosts, toBlogPostMeta } from '../../components/blog/posts'

const DEFAULT_SITE = new URL('https://numen.md')

/** Serves the RSS 2.0 XML feed of all published blog posts. */
export const GET: APIRoute = async (context) => {
  const posts = (await listPublishedPosts()).map(toBlogPostMeta)
  const site = context.site ?? DEFAULT_SITE
  const xml = buildRssXml(posts, site)

  return new Response(xml, {
    headers: {
      'Content-Type': 'application/rss+xml; charset=utf-8',
    },
  })
}
