/**
 * Tests for blog post ordering, date formatting, RSS 2.0 XML generation, and TechArticle JSON-LD.
 */
import assert from 'node:assert/strict'
import test from 'node:test'
import {
  buildRssXml,
  buildTechArticleJsonLd,
  escapeXml,
  formatPostDate,
  getPostPath,
  selectPublishedPosts,
} from '../src/components/blog/feed.ts'

test('selectPublishedPosts excludes drafts and sorts newest-first with id tie-breaker', () => {
  const entries = [
    { id: 'older', data: { draft: false, publishedAt: new Date('2026-01-10T00:00:00Z') } },
    { id: 'hidden', data: { draft: true, publishedAt: new Date('2026-12-31T00:00:00Z') } },
    { id: 'same-day-b', data: { draft: false, publishedAt: new Date('2026-06-15T00:00:00Z') } },
    { id: 'same-day-a', data: { draft: false, publishedAt: new Date('2026-06-15T00:00:00Z') } },
  ]

  const result = selectPublishedPosts(entries)
  assert.deepEqual(
    result.map((entry) => entry.id),
    ['same-day-a', 'same-day-b', 'older'],
  )
})

test('formatPostDate formats UTC dates without timezone drift', () => {
  assert.equal(formatPostDate(new Date('2026-12-09T00:00:00Z')), 'December 9, 2026')
  assert.equal(getPostPath('/hello-world/'), '/blog/hello-world/')
})

test('escapeXml escapes all XML special characters', () => {
  assert.equal(escapeXml(`A & B < "C" > 'D'`), 'A &amp; B &lt; &quot;C&quot; &gt; &apos;D&apos;')
})

test('buildRssXml emits valid RSS 2.0 channel for empty and populated post lists', () => {
  const site = new URL('https://numen.md')

  const emptyXml = buildRssXml([], site)
  assert.match(emptyXml, /^<\?xml version="1\.0" encoding="UTF-8"\?>/)
  assert.match(emptyXml, /<rss version="2\.0" xmlns:atom="http:\/\/www\.w3\.org\/2005\/Atom">/)
  assert.match(emptyXml, /<link>https:\/\/numen\.md\/blog\/<\/link>/)
  assert.doesNotMatch(emptyXml, /<item>/)

  const xml = buildRssXml(
    [
      {
        id: 'sync-design',
        title: 'Sync & Encryption <v1>',
        description: 'How "local-first" sync works.',
        publishedAt: new Date('2026-12-09T00:00:00Z'),
        author: 'Jiva Studio',
        tags: ['sync', 'security'],
        draft: false,
      },
    ],
    site,
  )

  assert.match(xml, /<title>Sync &amp; Encryption &lt;v1&gt;<\/title>/)
  assert.match(xml, /<link>https:\/\/numen\.md\/blog\/sync-design\/<\/link>/)
  assert.match(xml, /<guid isPermaLink="true">https:\/\/numen\.md\/blog\/sync-design\/<\/guid>/)
  assert.match(xml, /<description>How &quot;local-first&quot; sync works\.<\/description>/)
  assert.match(xml, /<pubDate>Wed, 09 Dec 2026 00:00:00 GMT<\/pubDate>/)
  assert.match(xml, /<category>sync<\/category>/)
  assert.match(xml, /<category>security<\/category>/)
})

test('buildTechArticleJsonLd produces schema.org TechArticle and escapes angle brackets', () => {
  const raw = buildTechArticleJsonLd(
    {
      id: 'post',
      title: 'Notes on </script> safety',
      description: 'Short summary',
      publishedAt: new Date('2026-12-09T00:00:00Z'),
      updatedAt: new Date('2026-12-10T00:00:00Z'),
      author: 'Jiva Studio',
      tags: ['astro', 'security'],
      draft: false,
    },
    'https://numen.md/blog/post',
    'https://jiva.studio',
  )

  assert.doesNotMatch(raw, /<\/script>/)
  const parsed = JSON.parse(raw)
  assert.equal(parsed['@context'], 'https://schema.org')
  assert.equal(parsed['@type'], 'TechArticle')
  assert.equal(parsed.headline, 'Notes on </script> safety')
  assert.equal(parsed.datePublished, '2026-12-09T00:00:00.000Z')
  assert.equal(parsed.dateModified, '2026-12-10T00:00:00.000Z')
  assert.equal(parsed.keywords, 'astro, security')
  assert.equal(parsed.mainEntityOfPage['@id'], 'https://numen.md/blog/post')
})
