import { getTagKey } from './tagKey'

/** The number of color tokens, --numen-tag-1 to --numen-tag-8 of @numen/ui, that tags are distinguished by. */
const PALETTE_SIZE = 8

function getHash(text: string): number {
  let hash = 0x811c9dc5
  for (const unit of text) {
    hash = Math.imul(hash ^ (unit.codePointAt(0) ?? 0), 0x01000193)
  }
  hash ^= hash >>> 16
  hash = Math.imul(hash, 0x85ebca6b)
  hash ^= hash >>> 13
  hash = Math.imul(hash, 0xc2b2ae35)
  hash ^= hash >>> 16
  return hash >>> 0
}

/** The number, 1 to 8, of the color token a tag is drawn in; the same for every spelling of the tag. */
export function getTagColor(tag: string): number {
  return (getHash(`${getTagKey(tag)}${tag.length}`) % PALETTE_SIZE) + 1
}
