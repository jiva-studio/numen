import fs from 'node:fs'
import path from 'node:path'
import { parse as parseVue } from '@vue/compiler-sfc'
import ts from 'typescript'
import { listPackages } from '../dependency-graph/check.mjs'
import { REPO_ROOT, failOnFindings, requireMatches } from '../../../lib/graph.mjs'

/** The package every window reaches the core through. */
export const CORE_CLIENT = '@numen/core-client'

/** Whether a file is a test or a story, which exercises the code from outside and is not shipped. */
export function isNotShipped(file) {
  return (
    /\.(test|spec|stories)\.ts$/.test(file) ||
    file.split('/').includes('testing') ||
    file.split('/').includes('testdata')
  )
}

/**
 * The source roots of the windows: the applications that declare `@numen/core-client` and are cut into layers, with an
 * entry `src/main.ts` and an `app` layer.
 */
export function listWindows(root) {
  return listPackages(root)
    .filter((one) => one.kind === 'application')
    .filter((one) => {
      const manifest = JSON.parse(fs.readFileSync(path.join(root, one.dir, 'package.json'), 'utf8'))
      return Object.keys({ ...manifest.dependencies, ...manifest.devDependencies }).includes(
        CORE_CLIENT,
      )
    })
    .map((one) => path.posix.join(one.dir, 'src'))
    .filter(
      (dir) =>
        fs.existsSync(path.join(root, dir, 'main.ts')) &&
        fs.existsSync(path.join(root, dir, 'app')),
    )
}

/** The longest file the app layer of a window holds; a longer one holds more than composition. */
export const APP_MAX_LINES = 300

/**
 * The files of a window's `app` layer that hold more than composition: a source file over `maxLines`, a file named
 * as a composable (`use<Name>.ts`) and a composable exported from any other file. State and behavior belong to a
 * slice; `app` creates, connects and orders slices.
 *
 * @param {Array<{ file: string, text: string }>} files The files under `app/`, with their text
 * @param {number} maxLines The longest file allowed
 * @returns {{ findings: Array<{ file: string, line: number, symbol: string }>, read: number }}
 */
export function findAppOverreach(files, maxLines = APP_MAX_LINES) {
  const findings = []
  const shipped = files.filter((one) => !isNotShipped(one.file))
  for (const { file, text } of shipped) {
    const count = text.split('\n').length - (text.endsWith('\n') ? 1 : 0)
    if (count > maxLines)
      findings.push({
        file,
        line: maxLines + 1,
        symbol: `${count} lines, at most ${maxLines} are allowed in app`,
      })
    if (/^use[A-Z]/.test(path.posix.basename(file)))
      findings.push({ file, line: 1, symbol: 'a composable file in app' })
    text.split('\n').forEach((line, at) => {
      const exported = /^export (?:async )?(?:function|const) (use[A-Z]\w*)/.exec(line)
      if (exported)
        findings.push({
          file,
          line: at + 1,
          symbol: `composable ${exported[1]} is exported from app`,
        })
    })
  }
  return { findings, read: shipped.length }
}

/** The most decisions one function of the app layer takes: an `if`, a `?:`, `&&`, `||`, `??`, a call of an array method with a callback, a loop or a `catch`. */
export const APP_MAX_DECISIONS_PER_FUNCTION = 1

/** The most decisions the functions of one file of the app layer take together. */
export const APP_MAX_DECISIONS_PER_FILE = 3

/** The calls that start a watcher, a listener or a timer, which belong to the slice that owns what they watch. */
const APP_FORBIDDEN_CALLS = new Set([
  'watch',
  'watchEffect',
  'watchPostEffect',
  'watchSyncEffect',
  'addEventListener',
  'removeEventListener',
  'setTimeout',
  'setInterval',
  'clearTimeout',
  'clearInterval',
  'requestAnimationFrame',
])

export const isFunctionNode = (node) =>
  ts.isFunctionDeclaration(node) ||
  ts.isFunctionExpression(node) ||
  ts.isArrowFunction(node) ||
  ts.isMethodDeclaration(node)

/** The array methods that take a callback and so decide over each element. */
export const ARRAY_CALLBACK_METHODS = new Set([
  'map',
  'filter',
  'find',
  'findIndex',
  'findLast',
  'findLastIndex',
  'some',
  'every',
  'reduce',
  'reduceRight',
  'flatMap',
  'sort',
  'toSorted',
  'forEach',
])

/** The operators that choose between two operands: `&&`, `||` and `??`. */
const CHOOSING_OPERATORS = new Set([
  ts.SyntaxKind.AmpersandAmpersandToken,
  ts.SyntaxKind.BarBarToken,
  ts.SyntaxKind.QuestionQuestionToken,
])

/** Whether a node is a point where the code takes one way or another over a value. */
function isDecision(node) {
  if (ts.isIfStatement(node) || ts.isConditionalExpression(node) || ts.isCatchClause(node))
    return true
  if (ts.isBinaryExpression(node) && CHOOSING_OPERATORS.has(node.operatorToken.kind)) return true
  if (
    ts.isCallExpression(node) &&
    ts.isPropertyAccessExpression(node.expression) &&
    ARRAY_CALLBACK_METHODS.has(node.expression.name.text) &&
    node.arguments.some((one) => ts.isArrowFunction(one) || ts.isFunctionExpression(one))
  )
    return true
  return (
    ts.isForStatement(node) ||
    ts.isForOfStatement(node) ||
    ts.isForInStatement(node) ||
    ts.isWhileStatement(node) ||
    ts.isDoStatement(node)
  )
}

/** The name a call is made by: `watch` for `watch(...)` and `globalThis.addEventListener(...)`. */
export function getCalledName(call) {
  const callee = call.expression
  if (ts.isIdentifier(callee)) return callee.text
  if (ts.isPropertyAccessExpression(callee)) return callee.name.text
  return undefined
}

/**
 * What the `app` layer of a window must not hold: a watcher, a listener or a timer, which a slice
 * owns, and code that decides over values (more than one `if`, `?:`, loop or `catch` in a function,
 * or more than a few in a file) or switches over them. `app` creates, connects and orders slices; a
 * rule over data belongs to the slice that owns the data.
 *
 * @param {Array<{ file: string, text: string }>} files The files under `app/`, with their text
 * @returns {{ findings: Array<{ file: string, line: number, symbol: string }>, read: number }}
 */
export function findAppLogic(files) {
  const findings = []
  const shipped = files.filter((one) => !isNotShipped(one.file))
  for (const { file, text } of shipped) {
    const source = ts.createSourceFile(
      file,
      readScriptText(file, text),
      ts.ScriptTarget.Latest,
      true,
      ts.ScriptKind.TS,
    )
    const lineOf = (node) => source.getLineAndCharacterOfPosition(node.getStart(source)).line + 1
    let total = 0
    const visit = (node, owner) => {
      if (ts.isCallExpression(node)) {
        const name = getCalledName(node)
        if (name && APP_FORBIDDEN_CALLS.has(name))
          findings.push({ file, line: lineOf(node), symbol: `calls ${name}` })
      }
      if (ts.isSwitchStatement(node))
        findings.push({ file, line: lineOf(node), symbol: 'a switch' })
      if (isDecision(node)) {
        total += 1
        owner.decisions += 1
        if (owner.decisions === APP_MAX_DECISIONS_PER_FUNCTION + 1) {
          findings.push({
            file,
            line: lineOf(node),
            symbol: `more than ${APP_MAX_DECISIONS_PER_FUNCTION} decision in a function`,
          })
        }
      }
      const next = isFunctionNode(node) ? { decisions: 0 } : owner
      ts.forEachChild(node, (child) => visit(child, next))
    }
    visit(source, { decisions: 0 })
    if (total > APP_MAX_DECISIONS_PER_FILE) {
      findings.push({
        file,
        line: 1,
        symbol: `${total} decisions, at most ${APP_MAX_DECISIONS_PER_FILE} are allowed in a file of app`,
      })
    }
  }
  return { findings, read: shipped.length }
}

/** The text of the script of a source file: the file itself, or the script blocks of a component. */
export function readScriptText(file, text) {
  if (!file.endsWith('.vue')) return text
  const { descriptor } = parseVue(text, { filename: file })
  return [descriptor.script?.content, descriptor.scriptSetup?.content].filter(Boolean).join('\n')
}

/** Whether an expression is an empty value: `{}`, `[]`, `undefined`, `null`, or a function that returns one. */
function isEmptyValue(node) {
  if (ts.isParenthesizedExpression(node)) return isEmptyValue(node.expression)
  if (ts.isObjectLiteralExpression(node)) return node.properties.length === 0
  if (ts.isArrayLiteralExpression(node)) return node.elements.length === 0
  if (node.kind === ts.SyntaxKind.NullKeyword) return true
  if (ts.isIdentifier(node)) return node.text === 'undefined'
  if (ts.isArrowFunction(node) || ts.isFunctionExpression(node) || ts.isMethodDeclaration(node)) {
    if (node.body && ts.isBlock(node.body))
      return (
        node.body.statements.length === 0 ||
        (node.body.statements.length === 1 &&
          ts.isReturnStatement(node.body.statements[0]) &&
          (node.body.statements[0].expression === undefined ||
            isEmptyValue(node.body.statements[0].expression)))
      )
    return node.body === undefined || isEmptyValue(node.body)
  }
  return false
}

/** Whether an object literal is empty or holds only empty values: a stub for a part made later. */
function isEmptyStub(node) {
  if (!ts.isObjectLiteralExpression(node)) return false
  return node.properties.every(
    (one) =>
      (ts.isPropertyAssignment(one) && isEmptyValue(one.initializer)) ||
      (ts.isMethodDeclaration(one) && isEmptyValue(one)),
  )
}

const STATE_FACTORIES = new Set(['ref', 'shallowRef', 'reactive', 'shallowReactive'])

/** Whether a node names `current` as a property. */
const namesCurrent = (name) =>
  name !== undefined &&
  (ts.isIdentifier(name) || ts.isStringLiteral(name)) &&
  name.text === 'current'

/** The forms of a part that is made empty and filled once the parts it needs exist, found in one source text. */
function findLateBindingsIn(file, text) {
  const found = []
  const source = ts.createSourceFile(
    file,
    readScriptText(file, text),
    ts.ScriptTarget.Latest,
    true,
    ts.ScriptKind.TS,
  )
  const add = (node, symbol) =>
    found.push({
      file,
      line: source.getLineAndCharacterOfPosition(node.getStart(source)).line + 1,
      symbol,
    })
  const visit = (node) => {
    if (ts.isPropertySignature(node) && node.questionToken && namesCurrent(node.name))
      add(node, 'a holder with an optional current')
    if (
      ts.isBinaryExpression(node) &&
      node.operatorToken.kind === ts.SyntaxKind.EqualsToken &&
      ts.isPropertyAccessExpression(node.left) &&
      node.left.name.text === 'current'
    ) {
      add(node, 'a holder assigned after it was made')
    }
    if (ts.isCallExpression(node)) {
      const callee = node.expression
      if (
        ts.isPropertyAccessExpression(callee) &&
        ts.isIdentifier(callee.expression) &&
        callee.expression.text === 'Object' &&
        callee.name.text === 'assign' &&
        node.arguments[0] &&
        !ts.isObjectLiteralExpression(node.arguments[0])
      ) {
        add(node, 'Object.assign fills an object that was made before')
      }
      if (ts.isPropertyAccessExpression(callee) && callee.name.text === 'provide')
        add(node, 'provide fills a state that was made before')
      if (
        ts.isIdentifier(callee) &&
        STATE_FACTORIES.has(callee.text) &&
        node.arguments[0] &&
        isEmptyStub(node.arguments[0])
      ) {
        add(node, `${callee.text} starts as an empty stub that is filled later`)
      }
    }
    if (ts.isInterfaceDeclaration(node) && !node.heritageClauses) {
      const fields = node.members.filter((one) => ts.isPropertySignature(one))
      if (fields.length >= 2 && fields.every((one) => one.questionToken))
        add(node, `interface ${node.name.text} has only optional fields`)
    }
    ts.forEachChild(node, visit)
  }
  visit(source)
  return found
}

/**
 * The places in a window's `app` layer that bind a part late: a `{ current?: ... }` holder, a `.current = ...`
 * assignment, an `Object.assign` onto an object made before, a `.provide(...)` call on a state, a `ref`, `shallowRef`
 * or `reactive` that starts as `{}` or as a stub of empty functions, and an interface whose fields are all optional.
 * `app` creates each part after the parts it needs; a part two others need is made first and handed to both. Read
 * from the syntax tree, so a form is found wherever it is written.
 *
 * @param {Array<{ file: string, text: string }>} files The files under `app/`, with their text
 * @returns {{ findings: Array<{ file: string, line: number, symbol: string }>, read: number }}
 */
export function findLateBindings(files) {
  const shipped = files.filter((one) => !isNotShipped(one.file))
  return {
    findings: shipped.flatMap(({ file, text }) => findLateBindingsIn(file, text)),
    read: shipped.length,
  }
}

export function listAppFiles(root) {
  const out = []
  const walk = (dir) => {
    for (const entry of fs.readdirSync(path.join(REPO_ROOT, dir), { withFileTypes: true })) {
      const next = path.posix.join(dir, entry.name)
      if (entry.isDirectory()) walk(next)
      else if (/\.(ts|vue)$/.test(entry.name))
        out.push({ file: next, text: fs.readFileSync(path.join(REPO_ROOT, next), 'utf8') })
    }
  }
  walk(path.posix.join(root, 'app'))
  return out
}

export function verifyAppIsComposition() {
  const findings = []
  let read = 0
  for (const root of listWindows(REPO_ROOT)) {
    const files = listAppFiles(root)
    const one = findAppOverreach(files)
    findings.push(...one.findings, ...findAppLogic(files).findings)
    read += one.read
  }
  requireMatches('Source files of the app layers', read)
  failOnFindings(
    'The app layer of a window holds more than composition: a long file, a composable, a watcher, a listener, a timer or code that decides over values',
    findings,
  )
}

export function verifyAppBindsInOrder() {
  const findings = []
  let read = 0
  for (const root of listWindows(REPO_ROOT)) {
    const one = findLateBindings(listAppFiles(root))
    findings.push(...one.findings)
    read += one.read
  }
  requireMatches('Source files of the app layers', read)
  failOnFindings('The app layer of a window binds a part late', findings)
}
