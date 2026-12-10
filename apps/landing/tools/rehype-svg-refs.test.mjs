/**
 * How SVG references in a blog article survive the sanitizer that prefixes their ids.
 */
import assert from 'node:assert/strict'
import test from 'node:test'
import { createMarkdownProcessor } from '@astrojs/markdown-remark'
import { rehypePlugins } from '../src/plugins/markdown.mjs'

const processor = await createMarkdownProcessor({ rehypePlugins, syntaxHighlight: false })

async function render(svg) {
  const { code } = await processor.render(`# Diagram\n\n<figure>\n${svg}\n</figure>\n`)
  return code
}

test('an arrow keeps its marker after the marker id is prefixed', async () => {
  const html = await render(
    '<svg viewBox="0 0 10 10"><defs><marker id="sync-arrow"><path d="M0 0L10 5"></path></marker></defs><line x1="0" y1="0" x2="10" y2="0" marker-end="url(#sync-arrow)"></line></svg>',
  )
  assert.match(html, /<marker id="user-content-sync-arrow"/)
  assert.match(html, /marker-end="url\(#user-content-sync-arrow\)"/)
})

test('a hatched rectangle keeps its pattern after the pattern id is prefixed', async () => {
  const html = await render(
    '<svg viewBox="0 0 10 10"><defs><pattern id="vad-pad-hatch" width="4" height="4"></pattern></defs><rect width="10" height="10" fill="url(#vad-pad-hatch)"></rect></svg>',
  )
  assert.match(html, /<pattern id="user-content-vad-pad-hatch"/)
  assert.match(html, /fill="url\(#user-content-vad-pad-hatch\)"/)
})

test('a clipped shape keeps its gradient fill and its clip path after their ids are prefixed', async () => {
  const html = await render(
    '<svg viewBox="0 0 10 10"><defs>' +
      '<linearGradient id="search-base"><stop offset="0" stop-color="#fff"></stop></linearGradient>' +
      '<linearGradient id="search-fade" href="#search-base" x2="1"></linearGradient>' +
      '<clipPath id="search-window"><rect width="5" height="5"></rect></clipPath>' +
      '</defs><circle cx="5" cy="5" r="5" fill="url(#search-fade)" clip-path="url(#search-window)"></circle></svg>',
  )
  assert.match(html, /<linearGradient id="user-content-search-fade" href="#user-content-search-base"/)
  assert.match(html, /<clipPath id="user-content-search-window"/)
  assert.match(html, /fill="url\(#user-content-search-fade\)"/)
  assert.match(html, /clip-path="url\(#user-content-search-window\)"/)
})

test('a reference to an id the page does not have is left as written', async () => {
  const html = await render('<svg viewBox="0 0 10 10"><rect width="10" height="10" fill="url(#elsewhere)"></rect></svg>')
  assert.match(html, /fill="url\(#elsewhere\)"/)
})
