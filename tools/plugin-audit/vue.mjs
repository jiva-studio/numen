/**
 * Splits a Vue single-file component into its top-level HTML comments, `<script>` blocks and
 * `<style>` blocks by their offsets in the file, scanning left to right so that a block inside an
 * HTML comment is part of the comment and an HTML comment inside a block is part of the block.
 */

const VUE_PARTS = /<!--[\s\S]*?(?:-->|$)|(<(script|style)\b([^>]*)>)([\s\S]*?)(?:<\/\2\s*>|$)/gi

const LANG_ATTRIBUTE = /\blang\s*=\s*["']?([\w-]+)/i

/**
 * Lists the HTML comments, script blocks and style blocks of a Vue file in order. For a block,
 * `start` and `end` delimit its content between the tags; for a comment, the whole comment.
 *
 * @param {string} text
 * @returns {{ kind: 'comment' | 'script' | 'style', start: number, end: number, lang: string | null }[]}
 */
export function listVueParts(text) {
  const parts = []
  for (const match of text.matchAll(VUE_PARTS)) {
    if (match[1] === undefined) {
      parts.push({
        kind: 'comment',
        start: match.index,
        end: match.index + match[0].length,
        lang: null,
      })
      continue
    }
    const start = match.index + match[1].length
    parts.push({
      kind: match[2].toLowerCase(),
      start,
      end: start + match[4].length,
      lang: LANG_ATTRIBUTE.exec(match[3])?.[1]?.toLowerCase() ?? null,
    })
  }
  return parts
}

/**
 * The script blocks of a Vue file: their text and the number of lines before each.
 *
 * @param {string} text
 * @returns {{ text: string, lineOffset: number, lang: string | null }[]}
 */
export function listVueScriptBlocks(text) {
  return listVueParts(text)
    .filter((part) => part.kind === 'script')
    .map((part) => ({
      text: text.slice(part.start, part.end),
      lineOffset: text.slice(0, part.start).split('\n').length - 1,
      lang: part.lang,
    }))
}
