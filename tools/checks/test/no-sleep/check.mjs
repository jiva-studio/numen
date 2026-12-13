// Rejects a timed wait used as synchronisation in a test. A test waits on a signal (a channel, an event,
// a condition it polls) or moves a fake clock; a fixed wait passes on a fast machine and fails on a slow one.
//
// Go (`_test.go`): `time.Sleep` and a bare `<-time.After(...)` statement, except inside the function given
// to `synctest.Test` or `synctest.Run` of `testing/synctest`, where time is the bubble's fake clock.
// `time.After` as the failure timeout of a `select` passes.
// TypeScript and JavaScript tests, stories and end-to-end tests: `waitForTimeout` with a delay other than 0,
// and a `setTimeout` with a delay other than 0 that settles the `new Promise` it is in. A file whose top-level
// `beforeEach` calls `vi.useFakeTimers()` runs on a fake clock, and its `setTimeout` passes.
//
//   node tools/checks/test/no-sleep/check.mjs            every tracked test file
//   node tools/checks/test/no-sleep/check.mjs a_test.go  the files named

import { execFileSync } from 'node:child_process'
import fs from 'node:fs'
import { pathToFileURL } from 'node:url'
import ts from 'typescript'

const GO_TEST = /_test\.go$/
const SCRIPT_TEST = /\.(test|spec|stories)\.(ts|tsx|mts|js|mjs)$/
const E2E_SCRIPT = /^tests\/e2e\/[^/]+\/tests\/.*\.(ts|mts|js|mjs)$/

const GO_TOKENS = /\/\/[^\n]*|\/\*[\s\S]*?(?:\*\/|$)|`[^`]*(?:`|$)|"(?:\\.|[^"\\\n])*(?:"|$)|'(?:\\.|[^'\\\n])*(?:'|$)/g

/** Go source with comments and runes, and strings unless kept, blanked to spaces; the line breaks stay. */
function blankGo(text, isStringKept) {
  return text.replace(GO_TOKENS, (token) => {
    const isString = token[0] === '`' || token[0] === '"'
    return isString && isStringKept ? token : token.replace(/[^\n]/g, ' ')
  })
}

/** The name a Go file gives the package at path, or null when it does not import it. */
function getImportName(code, path) {
  const header = code.split(/\n(?=func |type |var |const )/)[0]
  const pattern = new RegExp(`(?:^|[\\s(])(?:([A-Za-z_]\\w*|\\.)\\s+)?"${path}"`, 'm')
  const found = pattern.exec(header)
  if (!found) return null
  return found[1] === undefined || found[1] === 'import' ? path.split('/').at(-1) : found[1]
}

const getLine = (text, index) => text.slice(0, index).split('\n').length

/** The spans of the calls of synctest.Test and synctest.Run, as [open, close] offsets of their parentheses. */
function findBubbles(bare, synctestName) {
  if (!synctestName) return []
  const spans = []
  const opening = new RegExp(`\\b${synctestName}\\s*\\.\\s*(Test|Run)\\s*\\(`, 'g')
  for (const found of bare.matchAll(opening)) {
    const open = found.index + found[0].length - 1
    let depth = 0
    for (let at = open; at < bare.length; at++) {
      if (bare[at] === '(') depth++
      else if (bare[at] === ')' && --depth === 0) {
        spans.push([open, at])
        break
      }
    }
  }
  return spans
}

/** The 1-based lines of the timed waits of a Go test file. */
export function findGoSleeps(text) {
  const code = blankGo(text, true)
  const bare = blankGo(text, false)
  const timeName = getImportName(code, 'time')
  if (!timeName || timeName === '.' || timeName === '_') return []
  const bubbles = findBubbles(bare, getImportName(code, 'testing/synctest'))
  const isInBubble = (index) => bubbles.some(([open, close]) => index > open && index < close)
  const lines = []
  const sleep = new RegExp(`\\b${timeName}\\s*\\.\\s*Sleep\\s*\\(`, 'g')
  const after = new RegExp(`(^|[{;])[ \\t]*<-\\s*${timeName}\\s*\\.\\s*After\\s*\\(`, 'gm')
  for (const found of bare.matchAll(sleep)) if (!isInBubble(found.index)) lines.push(getLine(bare, found.index))
  for (const found of bare.matchAll(after)) {
    const index = found.index + found[1].length
    if (!isInBubble(index)) lines.push(getLine(bare, index))
  }
  return lines.sort((one, other) => one - other)
}

const isZero = (node) => node !== undefined && ts.isNumericLiteral(node) && Number(node.text) === 0

const getCalledName = (call) => {
  const callee = call.expression
  if (ts.isIdentifier(callee)) return callee.text
  if (ts.isPropertyAccessExpression(callee)) return callee.name.text
  return ''
}

const isFunction = (node) => ts.isArrowFunction(node) || ts.isFunctionExpression(node)

/** Whether a top-level beforeEach of the file calls vi.useFakeTimers. */
function isOnFakeTimers(file) {
  let isFake = false
  const visit = (node) => {
    if (ts.isCallExpression(node) && ts.isPropertyAccessExpression(node.expression) && node.expression.name.text === 'useFakeTimers') isFake = true
    ts.forEachChild(node, visit)
  }
  for (const statement of file.statements) {
    if (ts.isExpressionStatement(statement) && ts.isCallExpression(statement.expression) && getCalledName(statement.expression) === 'beforeEach') visit(statement)
  }
  return isFake
}

/** The names the file gives setTimeout: setTimeout itself and each const that holds it. */
function getTimerNames(file) {
  const names = new Set(['setTimeout'])
  const visit = (node) => {
    if (ts.isVariableDeclaration(node) && ts.isIdentifier(node.name) && node.initializer) {
      const value = node.initializer
      if ((ts.isIdentifier(value) && value.text === 'setTimeout') || (ts.isPropertyAccessExpression(value) && value.name.text === 'setTimeout')) names.add(node.name.text)
    }
    ts.forEachChild(node, visit)
  }
  visit(file)
  return names
}

/** The names of the parameters of the executor of the new Promise a node is in, or an empty set. */
function getSettlers(node) {
  for (let at = node.parent; at; at = at.parent) {
    if (!isFunction(at)) continue
    const call = at.parent
    if (call && ts.isNewExpression(call) && ts.isIdentifier(call.expression) && call.expression.text === 'Promise' && call.arguments?.[0] === at) {
      return new Set(at.parameters.map((one) => one.name).filter(ts.isIdentifier).map((one) => one.text))
    }
  }
  return new Set()
}

const isNaming = (node, names) => {
  let isFound = false
  const visit = (one) => {
    if (ts.isIdentifier(one) && names.has(one.text)) isFound = true
    else ts.forEachChild(one, visit)
  }
  visit(node)
  return isFound
}

/** The 1-based lines of the timed waits of a TypeScript or JavaScript test file. */
export function findScriptSleeps(text, name = 'test.ts') {
  if (!/setTimeout|waitForTimeout/.test(text)) return []
  const kind = name.endsWith('x') ? ts.ScriptKind.TSX : ts.ScriptKind.TS
  const file = ts.createSourceFile(name, text, ts.ScriptTarget.Latest, true, kind)
  const isFake = isOnFakeTimers(file)
  const timers = getTimerNames(file)
  const lines = []
  const flag = (node) => lines.push(file.getLineAndCharacterOfPosition(node.getStart(file)).line + 1)
  const visit = (node) => {
    if (ts.isCallExpression(node)) {
      const called = getCalledName(node)
      if (called === 'waitForTimeout' && !isZero(node.arguments[0])) flag(node)
      else if (!isFake && timers.has(called) && node.arguments.length > 1 && !isZero(node.arguments[1])) {
        const settlers = getSettlers(node)
        if (settlers.size > 0 && isNaming(node.arguments[0], settlers)) flag(node)
      }
    }
    ts.forEachChild(node, visit)
  }
  visit(file)
  return lines
}

function listFiles(args) {
  if (args.length > 0) return args
  return execFileSync('git', ['ls-files'], { encoding: 'utf8' })
    .split('\n')
    .filter((file) => GO_TEST.test(file) || SCRIPT_TEST.test(file) || E2E_SCRIPT.test(file))
}

if (import.meta.url === pathToFileURL(process.argv[1] ?? '').href) {
  let failures = 0
  for (const file of listFiles(process.argv.slice(2))) {
    if (!fs.existsSync(file)) continue
    const text = fs.readFileSync(file, 'utf8')
    const lines = GO_TEST.test(file) ? findGoSleeps(text) : findScriptSleeps(text, file)
    for (const line of lines) {
      console.log(`${file}:${line}: a timed wait synchronises the test: wait on a signal or move a fake clock`)
      failures++
    }
  }
  process.exit(failures > 0 ? 1 : 0)
}
