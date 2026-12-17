/** A piece of a line of prose: plain words, or a link to the note at `path`. */
export interface ProseSegment {
  readonly text: string
  readonly path?: string
}

/** One line of a note as the reader draws it. */
export interface ProseBlock {
  readonly kind: 'title' | 'heading' | 'item' | 'text'
  readonly segments: readonly ProseSegment[]
}

const LINK = /(\[\[[^\]]+\]\])/

/**
 * Reads the Markdown of a note into blocks: a `#` title, `##` headings, `-` list items and
 * plain lines. A `[[Title]]` link becomes a segment with the path `findPath` gives the title, or
 * plain words when it gives none.
 */
export function readProse(
  body: string,
  findPath: (title: string) => string | undefined,
): readonly ProseBlock[] {
  return body
    .split('\n')
    .filter((line) => line.trim() !== '')
    .map((line) => {
      if (line.startsWith('# ')) return { kind: 'title', segments: [{ text: line.slice(2) }] }
      if (line.startsWith('## ')) return { kind: 'heading', segments: [{ text: line.slice(3) }] }
      const isItem = line.startsWith('- ')
      const words = isItem ? line.slice(2) : line
      return { kind: isItem ? 'item' : 'text', segments: readSegments(words, findPath) }
    })
}

function readSegments(
  line: string,
  findPath: (title: string) => string | undefined,
): readonly ProseSegment[] {
  return line
    .split(LINK)
    .filter((part) => part !== '')
    .map((part) => {
      const title = /^\[\[(.+)\]\]$/.exec(part)?.[1]
      if (title === undefined) return { text: part }
      const path = findPath(title)
      return path === undefined ? { text: title } : { text: title, path }
    })
}
