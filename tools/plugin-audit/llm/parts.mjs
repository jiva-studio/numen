/**
 * Splits the code of an audit into parts the agent receives whole in its message. A long context
 * makes a model miss what it holds, so a part stays small, and the agent is given the code rather
 * than asked to open it: a run cannot answer on files it never saw.
 */

/** The characters of code in one part, about 30,000 tokens. */
export const PART_CHARS = 100_000

const numberLines = (lines, firstLine) =>
  lines.map((line, index) => `${String(firstLine + index).padStart(6)}\t${line}`).join('\n')

/**
 * Splits `files` into parts of at most `budget` characters, in path order so a folder stays
 * together. A file longer than `budget` is split into line ranges.
 *
 * @param {{ path: string, content: string }[]} files
 * @param {number} [budget]
 * @returns {{ path: string, firstLine: number, lastLine: number, lines: string[] }[][]}
 */
export function splitIntoParts(files, budget = PART_CHARS) {
  const pieces = []
  for (const file of [...files].sort((a, b) => a.path.localeCompare(b.path))) {
    const lines = file.content.split('\n')
    let start = 0
    while (start < lines.length) {
      let size = 0
      let end = start
      while (end < lines.length && (end === start || size + lines[end].length + 1 <= budget)) {
        size += lines[end].length + 1
        end += 1
      }
      pieces.push({
        path: file.path,
        firstLine: start + 1,
        lastLine: end,
        lines: lines.slice(start, end),
        size,
      })
      start = end
    }
  }
  const parts = []
  let current = []
  let used = 0
  for (const { size, ...piece } of pieces) {
    if (current.length > 0 && used + size > budget) {
      parts.push(current)
      current = []
      used = 0
    }
    current.push(piece)
    used += size
  }
  if (current.length > 0) parts.push(current)
  return parts
}

/**
 * The code of part `index` of `count`, each file with its path, line range and numbered lines.
 *
 * @param {{ path: string, firstLine: number, lastLine: number, lines: string[] }[]} part
 * @param {number} index - from 1
 * @param {number} count
 * @returns {string}
 */
export function renderPart(part, index, count) {
  return [
    `Code to audit: part ${index} of ${count}. Every line of it is below; read all of it.`,
    ...part.map(
      (piece) =>
        `<file path="${piece.path}" lines="${piece.firstLine}-${piece.lastLine}">\n${numberLines(piece.lines, piece.firstLine)}\n</file>`,
    ),
  ].join('\n')
}

/** The characters of code in `parts`, as `coverage` counts them. */
export const countPartChars = (parts) =>
  parts
    .flat()
    .reduce((sum, piece) => sum + piece.lines.reduce((n, line) => n + line.length + 1, 0), 0)
