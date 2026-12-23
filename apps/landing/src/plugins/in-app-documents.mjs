/**
 * The legal documents the phone opens, on pages under `/in-app/` without the header and the footer
 * of the site. A document is the text of its full page; its links to pages of the site lead to
 * other pages under `/in-app/`, so a reader who came from the phone reaches no page that sells.
 */
import { createMarkdownProcessor } from '@astrojs/markdown-remark'
import seller from '../../seller.json' with { type: 'json' }
import { rehypePlugins } from './markdown.mjs'
import { remarkSeller } from './remark-seller.mjs'

const IN_APP_ROOT = '/in-app/'

/** The ids of the documents, a set closed under their links to pages of the site. */
export const IN_APP_DOCUMENTS = [
  'compute/privacy',
  'compute/terms',
  'privacy',
  'sync/privacy',
  'sync/refunds',
  'sync/terms',
]

/**
 * Points every link to a page of the site at the page of the same document under `/in-app/`, and
 * throws for a page that has none there.
 */
function rehypeInAppLinks() {
  return (tree) => {
    walk(tree)
  }
}

/**
 * Renders the Markdown of a legal document for its page under `/in-app/`.
 *
 * @param {string} markdown
 * @returns {Promise<string>} The HTML
 */
export async function renderInAppDocument(markdown) {
  const processor = await createMarkdownProcessor({
    remarkPlugins: [remarkSeller(seller)],
    rehypePlugins: [...rehypePlugins, rehypeInAppLinks],
  })
  const { code } = await processor.render(markdown)
  return code
}

function getInAppHref(href) {
  const url = new URL(href, 'https://numen.md')
  if (href.startsWith('#') || !/(^|\.)numen\.md$/.test(url.hostname)) return href
  const id = url.pathname.replace(/^\/|\/$/g, '')
  if (url.hostname !== 'numen.md' || !IN_APP_DOCUMENTS.includes(id)) {
    throw new Error(`A legal document the phone opens links to ${href}, which has no page under ${IN_APP_ROOT}`)
  }
  return `${IN_APP_ROOT}${id}/${url.search}${url.hash}`
}

function walk(node) {
  if (node.type === 'element' && node.tagName === 'a' && typeof node.properties?.href === 'string') {
    node.properties.href = getInAppHref(node.properties.href)
  }
  for (const child of node.children ?? []) walk(child)
}
