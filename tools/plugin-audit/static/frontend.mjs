/**
 * Scans TypeScript, JavaScript, and Vue script blocks using the TypeScript AST for dangerous
 * dynamic execution and cookie access: `eval`, `new Function`, dynamic `import(variable)`, and
 * `document.cookie`.
 */
import ts from 'typescript'
import { listVueScriptBlocks } from '../vue.mjs'

const getLineNumber = (sourceFile, pos, lineOffset) =>
  sourceFile.getLineAndCharacterOfPosition(pos).line + 1 + lineOffset

const parseScript = (file, text) => {
  const kind = file.endsWith('.tsx') || file.endsWith('.jsx') ? ts.ScriptKind.TSX : ts.ScriptKind.TS
  return ts.createSourceFile(file, text, ts.ScriptTarget.Latest, true, kind)
}

const isWindowOrGlobal = (expr) =>
  ts.isIdentifier(expr) &&
  (expr.text === 'window' || expr.text === 'globalThis' || expr.text === 'self')

const readGlobalMemberName = (expr) => {
  if (ts.isPropertyAccessExpression(expr) && isWindowOrGlobal(expr.expression)) {
    return expr.name.text
  }
  if (
    ts.isElementAccessExpression(expr) &&
    isWindowOrGlobal(expr.expression) &&
    ts.isStringLiteralLike(expr.argumentExpression)
  ) {
    return expr.argumentExpression.text
  }
  return null
}

const isGlobalName = (expr, name) =>
  (ts.isIdentifier(expr) && expr.text === name) || readGlobalMemberName(expr) === name

const isEvalCall = (node) => isGlobalName(node.expression, 'eval')

const isFunctionConstructor = (expr) => isGlobalName(expr, 'Function')

const isCallee = (node) =>
  (ts.isCallExpression(node.parent) || ts.isNewExpression(node.parent)) &&
  node.parent.expression === node

const isNamePosition = (node) => {
  const { parent } = node
  if (ts.isPropertyAccessExpression(parent)) return parent.name === node
  if (ts.isBindingElement(parent) || ts.isImportSpecifier(parent) || ts.isExportSpecifier(parent)) {
    return true
  }
  if (ts.isQualifiedName(parent) || ts.isTypeReferenceNode(parent)) return true
  return 'name' in parent && parent.name === node && !ts.isShorthandPropertyAssignment(parent)
}

const isEvalReference = (node) => {
  if (ts.isIdentifier(node) && node.text === 'eval') {
    return !isCallee(node) && !isNamePosition(node)
  }
  return readGlobalMemberName(node) === 'eval' && !isCallee(node)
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
  const blocks = file.endsWith('.vue') ? listVueScriptBlocks(text) : [{ text, lineOffset: 0 }]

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
      } else if (isEvalReference(node)) {
        findings.push({
          severity: 'critical',
          layer: 'static',
          rule: 'eval',
          file,
          line: getLineNumber(sourceFile, node.getStart(sourceFile), block.lineOffset),
          message: 'Reference to eval as a value (indirect eval).',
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
