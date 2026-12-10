/**
 * rehype-sanitize prefixes every `id` with `clobberPrefix` but leaves the
 * references that point at it: `url(#id)` in any attribute and `#id` in
 * `href` and `xlink:href`. Inside an `<svg>` this points those references at
 * the prefixed ids of the same page; a reference to an id the page does not
 * have is left as written.
 */
import { defaultSchema } from 'rehype-sanitize'

const urlReference = /url\(\s*(['"]?)#([^'")\s]+)\1\s*\)/g
const hrefProperties = new Set(['href', 'xLinkHref'])

export function rehypeSvgRefs(prefix = defaultSchema.clobberPrefix ?? '') {
  return (tree) => {
    const ids = new Set()
    visit(tree, false, (node) => {
      if (typeof node.properties?.id === 'string') ids.add(node.properties.id)
    })
    const prefixed = (id) => (ids.has(prefix + id) ? prefix + id : undefined)
    visit(tree, false, (node, inSvg) => {
      if (!inSvg) return
      for (const [name, value] of Object.entries(node.properties ?? {})) {
        if (typeof value !== 'string' || name === 'id') continue
        if (hrefProperties.has(name)) {
          const target = value.startsWith('#') ? prefixed(value.slice(1)) : undefined
          if (target) node.properties[name] = `#${target}`
          continue
        }
        node.properties[name] = value.replace(urlReference, (whole, quote, id) => {
          const target = prefixed(id)
          return target ? `url(${quote}#${target}${quote})` : whole
        })
      }
    })
  }
}

function visit(node, inSvg, fn) {
  const nested = inSvg || (node?.type === 'element' && node.tagName === 'svg')
  if (node?.type === 'element') fn(node, nested)
  for (const child of node?.children ?? []) visit(child, nested, fn)
}
