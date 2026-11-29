/**
 * Fills the seller's details into the legal documents: `{{seller.name}}` in text, code and link
 * addresses becomes the value of that field of `seller.json`.
 */
export function remarkSeller(seller) {
  const fill = (text) =>
    text.replace(/\{\{seller\.(\w+)\}\}/g, (match, field) => seller[field] ?? match)
  const walk = (node) => {
    for (const key of ['value', 'url']) {
      if (typeof node[key] === 'string') node[key] = fill(node[key])
    }
    for (const child of node.children ?? []) walk(child)
  }
  return () => walk
}
