/**
 * rehype-sanitize prefixes every `id` with `clobberPrefix` but leaves the
 * `url(#id)` values that point at it, so SVG markers and patterns stop
 * resolving. This points those values at the prefixed ids of the same page.
 */
import { defaultSchema } from 'rehype-sanitize'

const referenceProperties = ['fill', 'stroke', 'markerStart', 'markerMid', 'markerEnd']

export function rehypeSvgRefs(prefix = defaultSchema.clobberPrefix ?? '') {
  return (tree) => {
    const ids = new Set()
    visit(tree, (node) => {
      if (typeof node.properties?.id === 'string') ids.add(node.properties.id)
    })
    visit(tree, (node) => {
      for (const name of referenceProperties) {
        const value = node.properties?.[name]
        if (typeof value !== 'string') continue
        const match = /^url\(#(.+)\)$/.exec(value.trim())
        if (match && ids.has(prefix + match[1])) {
          node.properties[name] = `url(#${prefix}${match[1]})`
        }
      }
    })
  }
}

function visit(node, fn) {
  if (node?.type === 'element') fn(node)
  for (const child of node?.children ?? []) visit(child, fn)
}
