/**
 * Ends the address of every link to a page of the site in a slash, the form the
 * site's canonical URLs and sitemap use. A link to a file (a last segment with a
 * dot), to another host or within the page is left as written.
 */
export function rehypePageLinks() {
  return (tree) => {
    walk(tree)
  }
}

/** Returns a root-relative page address with a slash at the end of its path. */
export function getPageHref(href) {
  if (!href.startsWith('/') || href.startsWith('//')) return href
  const end = href.search(/[?#]/)
  const path = end === -1 ? href : href.slice(0, end)
  const rest = end === -1 ? '' : href.slice(end)
  if (path.endsWith('/') || path.slice(path.lastIndexOf('/')).includes('.')) return href
  return `${path}/${rest}`
}

function walk(node) {
  if (node.type === 'element' && node.tagName === 'a' && typeof node.properties?.href === 'string') {
    node.properties.href = getPageHref(node.properties.href)
  }
  for (const child of node.children ?? []) walk(child)
}
