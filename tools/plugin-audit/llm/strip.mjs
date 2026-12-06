/**
 * Strips comments from Go, TypeScript/JavaScript, CSS and Vue source files before LLM input
 * to remove prompt-injection text while preserving line numbers.
 */
import ts from 'typescript'
import { listVueParts } from '../vue.mjs'

const blankRange = (text) => text.replace(/[^\r\n]/g, ' ')

const blankRanges = (source, ranges) => {
  if (ranges.length === 0) return source
  const sorted = [...ranges].sort((a, b) => a.start - b.start)
  let out = ''
  let at = 0
  for (const { start, end } of sorted) {
    if (end <= at) continue
    const from = Math.max(start, at)
    out += source.slice(at, from) + blankRange(source.slice(from, end))
    at = end
  }
  return out + source.slice(at)
}

const getScriptKind = (file) => {
  if (/\.tsx$/i.test(file)) return ts.ScriptKind.TSX
  if (/\.jsx$/i.test(file)) return ts.ScriptKind.JSX
  if (/\.[cm]?js$/i.test(file)) return ts.ScriptKind.JS
  return ts.ScriptKind.TS
}

const listScriptComments = (source, scriptKind) => {
  const sourceFile = ts.createSourceFile('file', source, ts.ScriptTarget.Latest, true, scriptKind)
  const ranges = []
  const addRanges = (found) => {
    for (const range of found ?? []) ranges.push({ start: range.pos, end: range.end })
  }
  const visit = (node) => {
    if (node.kind >= ts.SyntaxKind.FirstJSDocNode && node.kind <= ts.SyntaxKind.LastJSDocNode)
      return
    const children = node.getChildren(sourceFile)
    if (children.length === 0) {
      addRanges(ts.getLeadingCommentRanges(source, node.pos))
      addRanges(ts.getTrailingCommentRanges(source, node.end))
      return
    }
    for (const child of children) visit(child)
  }
  visit(sourceFile)
  return ranges
}

const stripScriptComments = (source, scriptKind) =>
  blankRanges(source, listScriptComments(source, scriptKind))

/**
 * Go comments the compiler reads: directives such as `//go:embed`, `//go:linkname` and
 * `//export`, and the cgo preamble, the comment just above `import "C"`, which is C code.
 */
const GO_DIRECTIVE = /^\/\/(?:go:[a-z]+|export |extern |line )[^\n]*/
const CGO_PREAMBLE = /(?:(?:[ \t]*\/\/[^\n]*\n)+|\/\*[\s\S]*?\*\/[ \t]*\n)[ \t]*import[ \t]+"C"/g

const listCgoPreambles = (source) =>
  [...source.matchAll(CGO_PREAMBLE)].map((match) => ({
    start: match.index,
    end: match.index + match[0].lastIndexOf('import'),
  }))

const stripCStyleComments = (source, { hasLineComments = true, isGo = false } = {}) => {
  const kept = isGo ? listCgoPreambles(source) : []
  let out = ''
  let i = 0
  const len = source.length
  while (i < len) {
    const preamble = kept.find((range) => range.start === i)
    if (preamble) {
      out += source.slice(preamble.start, preamble.end)
      i = preamble.end
      continue
    }
    const ch = source[i]
    const next = source[i + 1]
    if (isGo && ch === '/' && next === '/') {
      const directive = GO_DIRECTIVE.exec(source.slice(i, source.indexOf('\n', i) + 1 || len))
      if (directive) {
        out += directive[0]
        i += directive[0].length
        continue
      }
    }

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

    if (hasLineComments && ch === '/' && next === '/') {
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

const LINE_COMMENT_STYLES = new Set(['scss', 'sass', 'less', 'stylus'])

const stripVuePart = (part, content) => {
  if (part.kind === 'comment') return blankRange(content)
  if (part.kind === 'script') {
    const kind =
      part.lang === 'tsx'
        ? ts.ScriptKind.TSX
        : part.lang === 'jsx'
          ? ts.ScriptKind.JSX
          : ts.ScriptKind.TS
    return stripScriptComments(content, kind)
  }
  return stripCStyleComments(content, { hasLineComments: LINE_COMMENT_STYLES.has(part.lang) })
}

const stripVueComments = (source) => {
  let out = ''
  let at = 0
  for (const part of listVueParts(source)) {
    out += source.slice(at, part.start) + stripVuePart(part, source.slice(part.start, part.end))
    at = part.end
  }
  return out + source.slice(at)
}

/**
 * Strips comments from `text` based on the extension of `file`, preserving line numbers.
 *
 * @param {string} file
 * @param {string} text
 * @returns {string}
 */
export function stripComments(file, text) {
  if (/\.vue$/i.test(file)) return stripVueComments(text)
  if (/\.[cm]?[jt]sx?$/i.test(file)) return stripScriptComments(text, getScriptKind(file))
  if (/\.go$/i.test(file)) return stripCStyleComments(text, { isGo: true })
  if (/\.css$/i.test(file)) return stripCStyleComments(text, { hasLineComments: false })
  return text
}
