/**
 * Strips comments from Go, TypeScript/JavaScript, and Vue source files before LLM input
 * to remove prompt-injection text while preserving line numbers.
 */

const stripCStyleComments = (source) => {
  let out = ''
  let i = 0
  const len = source.length
  while (i < len) {
    const ch = source[i]
    const next = source[i + 1]

    if (ch === '"' || ch === "'" || ch === '`') {
      const quote = ch
      out += ch
      i += 1
      while (i < len) {
        const cur = source[i]
        out += cur
        i += 1
        if (cur === '\\' && quote !== '`' && i < len) {
          out += source[i]
          i += 1
          continue
        }
        if (cur === quote) break
      }
      continue
    }

    if (ch === '/' && next === '/') {
      i += 2
      while (i < len && source[i] !== '\n') i += 1
      continue
    }

    if (ch === '/' && next === '*') {
      i += 2
      while (i < len) {
        if (source[i] === '*' && source[i + 1] === '/') {
          i += 2
          break
        }
        if (source[i] === '\n') out += '\n'
        i += 1
      }
      continue
    }

    out += ch
    i += 1
  }
  return out
}

const stripHtmlComments = (source) =>
  source.replace(/<!--[\s\S]*?-->/g, (match) => match.replace(/[^\n]/g, ''))

/**
 * Strips comments from `text` based on the extension of `file`, preserving line numbers.
 *
 * @param {string} file
 * @param {string} text
 * @returns {string}
 */
export function stripComments(file, text) {
  if (file.endsWith('.vue')) {
    return stripCStyleComments(stripHtmlComments(text))
  }
  if (/\.(?:go|[cm]?[jt]sx?|css)$/i.test(file)) {
    return stripCStyleComments(text)
  }
  return text
}
