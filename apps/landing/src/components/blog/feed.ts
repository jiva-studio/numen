export interface BlogPostMeta {
  id: string
  title: string
  description: string
  publishedAt: Date
  updatedAt?: Date | undefined
  author: string
  tags: readonly string[]
  draft: boolean
}

const DATE_FORMAT = new Intl.DateTimeFormat('en-US', {
  year: 'numeric',
  month: 'long',
  day: 'numeric',
  timeZone: 'UTC',
})

/** Formats a publication date in UTC so calendar days match frontmatter regardless of build timezone. */
export function formatPostDate(date: Date): string {
  return DATE_FORMAT.format(date)
}

/** Returns the canonical path of a blog post from its content collection id. */
export function getPostPath(id: string): string {
  const slug = id.replace(/^\/+|\/+$/g, '')
  return `/blog/${slug}/`
}

/** Filters out drafts and orders posts newest-first with a deterministic id tie-breaker. */
export function selectPublishedPosts<T extends { id: string; data: { draft: boolean; publishedAt: Date } }>(
  entries: readonly T[],
): T[] {
  return entries
    .filter((entry) => !entry.data.draft)
    .sort((a, b) => {
      const diff = b.data.publishedAt.valueOf() - a.data.publishedAt.valueOf()
      return diff !== 0 ? diff : a.id.localeCompare(b.id)
    })
}

/** Escapes XML special characters for safe interpolation inside RSS text and attribute nodes. */
export function escapeXml(value: string): string {
  return value
    .replaceAll('&', '&amp;')
    .replaceAll('<', '&lt;')
    .replaceAll('>', '&gt;')
    .replaceAll('"', '&quot;')
    .replaceAll("'", '&apos;')
}

/** Builds a valid RSS 2.0 XML document for the published blog posts. */
export function buildRssXml(posts: readonly BlogPostMeta[], site: URL): string {
  const blogUrl = new URL('/blog/', site).href
  const feedUrl = new URL('/blog/rss.xml', site).href
  const latestDate = posts[0]?.publishedAt

  const items = posts
    .map((post) => {
      const postUrl = new URL(getPostPath(post.id), site).href
      const categories = post.tags
        .map((tag) => `      <category>${escapeXml(tag)}</category>`)
        .join('\n')
      const lines = [
        '    <item>',
        `      <title>${escapeXml(post.title)}</title>`,
        `      <link>${escapeXml(postUrl)}</link>`,
        `      <guid isPermaLink="true">${escapeXml(postUrl)}</guid>`,
        `      <description>${escapeXml(post.description)}</description>`,
        `      <pubDate>${post.publishedAt.toUTCString()}</pubDate>`,
        ...(categories ? [categories] : []),
        '    </item>',
      ]
      return lines.join('\n')
    })
    .join('\n')

  const headerLines = [
    '<?xml version="1.0" encoding="UTF-8"?>',
    '<rss version="2.0" xmlns:atom="http://www.w3.org/2005/Atom">',
    '  <channel>',
    '    <title>numen blog</title>',
    `    <link>${escapeXml(blogUrl)}</link>`,
    '    <description>Notes, releases, and engineering articles from Numen.</description>',
    '    <language>en</language>',
    `    <atom:link href="${escapeXml(feedUrl)}" rel="self" type="application/rss+xml" />`,
    ...(latestDate ? [`    <lastBuildDate>${latestDate.toUTCString()}</lastBuildDate>`] : []),
    ...(items ? [items] : []),
    '  </channel>',
    '</rss>',
  ]

  return `${headerLines.join('\n')}\n`
}

/** Builds the serialized schema.org TechArticle JSON-LD payload for a blog post. */
export function buildTechArticleJsonLd(
  post: BlogPostMeta,
  canonicalUrl: string,
  publisherUrl: string,
): string {
  const payload: Record<string, unknown> = {
    '@context': 'https://schema.org',
    '@type': 'TechArticle',
    headline: post.title,
    description: post.description,
    datePublished: post.publishedAt.toISOString(),
    author: {
      '@type': 'Organization',
      name: post.author,
      url: publisherUrl,
    },
    publisher: {
      '@type': 'Organization',
      name: 'Jiva Studio',
      url: publisherUrl,
    },
    mainEntityOfPage: {
      '@type': 'WebPage',
      '@id': canonicalUrl,
    },
  }

  if (post.updatedAt) {
    payload.dateModified = post.updatedAt.toISOString()
  }

  if (post.tags.length > 0) {
    payload.keywords = post.tags.join(', ')
  }

  return JSON.stringify(payload).replaceAll('<', '\\u003c')
}
