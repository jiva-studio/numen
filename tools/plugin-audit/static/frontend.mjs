/**
 * Scans TypeScript, JavaScript, and Vue script blocks using the TypeScript AST for dangerous
 * dynamic execution and cookie access: `eval`, `new Function`, dynamic `import(variable)`, and
 * `document.cookie`.
 */
import ts from 'typescript'
import { readVueScripts } from '../../plugin-registry/tssource.mjs'

const getLineNumber = (sourceFile, pos, lineOffset) =>
  sourceFile.getLineAndCharacterOfPosition(pos).line + 1 + lineOffset

const parseScript = (file, text) => {
  const kind = file.endsWith('.tsx') || file.endsWith('.jsx') ? ts.ScriptKind.TSX : ts.ScriptKind.TS
  return ts.createSourceFile(file, text, ts.ScriptTarget.Latest, true, kind)
}

const getVueScriptBlocks = (text) => {
  const blocks = []
  const scripts = readVueScripts(text)
  let searchFrom = 0
  for (const script of scripts) {
    const at = text.indexOf(script, searchFrom)
    const lineOffset = at === -1 ? 0 : text.slice(0, at).split('\n').length - 1
    blocks.push({ text: script, lineOffset })
    if (at !== -1) searchFrom = at + script.length
  }
  return blocks
}

const isWindowOrGlobal = (expr) =>
  ts.isIdentifier(expr) &&
  (expr.text === 'window' || expr.text === 'globalThis' || expr.text === 'self')

const isEvalCall = (node) => {
  if (ts.isIdentifier(node.expression) && node.expression.text === 'eval') return true
  if (
    ts.isPropertyAccessExpression(node.expression) &&
    isWindowOrGlobal(node.expression.expression) &&
    node.expression.name.text === 'eval'
  ) {
    return true
  }
  return false
}

const isFunctionConstructor = (expr) => {
  if (ts.isIdentifier(expr) && expr.text === 'Function') return true
  if (
    ts.isPropertyAccessExpression(expr) &&
    isWindowOrGlobal(expr.expression) &&
    expr.name.text === 'Function'
  ) {
    return true
  }
  return false
}

const isDocumentCookie = (node) =>
  ts.isPropertyAccessExpression(node) &&
  ts.isIdentifier(node.expression) &&
  node.expression.text === 'document' &&
  node.name.text === 'cookie'

/**
 * Scans `text` of frontend `file` (`.ts`, `.tsx`, `.js`, `.jsx`, `.mjs`, `.cjs`, `.vue`) for
 * dangerous dynamic execution and cookie access.
 *
 * @param {string} file - relative path
 * @param {string} text
 * @returns {{ severity: 'critical' | 'warning', layer: 'static', rule: string, file: string, line: number, message: string }[]}
 */
export function scanFrontend(file, text) {
  const findings = []
  const blocks = file.endsWith('.vue') ? getVueScriptBlocks(text) : [{ text, lineOffset: 0 }]

  for (const block of blocks) {
    const sourceFile = parseScript(file, block.text)
    const walk = (node) => {
      if (ts.isCallExpression(node)) {
        if (isEvalCall(node)) {
          findings.push({
            severity: 'critical',
            layer: 'static',
            rule: 'eval',
            file,
            line: getLineNumber(sourceFile, node.getStart(sourceFile), block.lineOffset),
            message: 'Dynamic code execution via eval().',
          })
        } else if (isFunctionConstructor(node.expression)) {
          findings.push({
            severity: 'critical',
            layer: 'static',
            rule: 'new-function',
            file,
            line: getLineNumber(sourceFile, node.getStart(sourceFile), block.lineOffset),
            message: 'Dynamic code execution via Function().',
          })
        } else if (
          node.expression.kind === ts.SyntaxKind.ImportKeyword &&
          node.arguments.length > 0 &&
          !ts.isStringLiteralLike(node.arguments[0])
        ) {
          findings.push({
            severity: 'warning',
            layer: 'static',
            rule: 'dynamic-import',
            file,
            line: getLineNumber(sourceFile, node.getStart(sourceFile), block.lineOffset),
            message: 'Dynamic import() with non-literal specifier.',
          })
        }
      } else if (ts.isNewExpression(node) && isFunctionConstructor(node.expression)) {
        findings.push({
          severity: 'critical',
          layer: 'static',
          rule: 'new-function',
          file,
          line: getLineNumber(sourceFile, node.getStart(sourceFile), block.lineOffset),
          message: 'Dynamic code execution via new Function().',
        })
      } else if (isDocumentCookie(node)) {
        findings.push({
          severity: 'warning',
          layer: 'static',
          rule: 'document-cookie',
          file,
          line: getLineNumber(sourceFile, node.getStart(sourceFile), block.lineOffset),
          message: 'Accesses document.cookie.',
        })
      }
      ts.forEachChild(node, walk)
    }
    walk(sourceFile)
  }

  return findings
}
