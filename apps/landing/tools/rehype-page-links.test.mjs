/**
 * How the Markdown pages of the site write a link to another page of the site.
 */
import assert from 'node:assert/strict'
import test from 'node:test'
import { createMarkdownProcessor } from '@astrojs/markdown-remark'
import { rehypePlugins } from '../src/plugins/markdown.mjs'

const processor = await createMarkdownProcessor({ rehypePlugins, syntaxHighlight: false })

async function render(markdown) {
  const { code } = await processor.render(markdown)
  return code
}

test('a link to a page of the site ends in a slash', async () => {
  const html = await render('See the [Sync terms](/sync/terms) and [why graphs tangle](/blog/why-graphs).')
  assert.match(html, /href="\/sync\/terms\/"/)
  assert.match(html, /href="\/blog\/why-graphs\/"/)
})

test('a link to a section of a page puts the slash before the fragment', async () => {
  const html = await render('[Download](/#get) or [choose a plan](/sync#pricing).')
  assert.match(html, /href="\/#get"/)
  assert.match(html, /href="\/sync\/#pricing"/)
})

test('a link to a file, another host or the same page is kept as written', async () => {
  const html = await render(
    '[feed](/blog/rss.xml), [docs](https://docs.numen.md/install), [forum](//forum.numen.md/latest), [above](#top)',
  )
  assert.match(html, /href="\/blog\/rss\.xml"/)
  assert.match(html, /href="https:\/\/docs\.numen\.md\/install"/)
  assert.match(html, /href="\/\/forum\.numen\.md\/latest"/)
  assert.match(html, /href="#top"/)
})
