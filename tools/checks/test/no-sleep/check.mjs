// Rejects a timed wait used as synchronisation in a test. A test waits on a signal (a channel, an event,
// a condition it polls) or moves a fake clock; a fixed wait passes on a fast machine and fails on a slow one.
//
// Go (`_test.go`): `main.go` reads the syntax tree and the types of each file; its package comment says what it rejects.
// TypeScript and JavaScript tests, stories and end-to-end tests: `waitForTimeout` with a delay other than 0,
// and a `setTimeout` with a delay other than 0 that settles the `new Promise` it is in. A timer passes where
// fake timers are on: after a `vi.useFakeTimers()` statement of a block that holds it, with no
// `vi.useRealTimers()` statement between, or in a block whose `beforeEach` or `beforeAll` hook calls it.
//
//   node tools/checks/test/no-sleep/check.mjs            every tracked test file
//   node tools/checks/test/no-sleep/check.mjs a_test.go  the files named

import { execFileSync, spawnSync } from 'node:child_process'
import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath, pathToFileURL } from 'node:url'
import ts from 'typescript'

const HERE = path.dirname(fileURLToPath(import.meta.url))
const MESSAGE = 'a timed wait synchronizes the test: wait on a signal or move a fake clock'
const GO_TEST = /_test\.go$/
const SCRIPT_TEST = /\.(test|spec|stories)\.(ts|tsx|mts|js|mjs)$/
const E2E_SCRIPT = /^tests\/e2e\/[^/]+\/tests\/.*\.(ts|mts|js|mjs)$/

const isZero = (node) => node !== undefined && ts.isNumericLiteral(node) && Number(node.text) === 0

const getCalledName = (call) => {
  const callee = call.expression
  if (ts.isIdentifier(callee)) return callee.text
  if (ts.isPropertyAccessExpression(callee)) return callee.name.text
  return ''
}

const isFunction = (node) => ts.isArrowFunction(node) || ts.isFunctionExpression(node)

const isMethodStatement = (statement, name) =>
  ts.isExpressionStatement(statement) &&
  ts.isCallExpression(statement.expression) &&
  ts.isPropertyAccessExpression(statement.expression.expression) &&
  statement.expression.expression.name.text === name

/** Whether a statement turns fake timers on (true) or off (false) for the statements after it, or undefined. */
function getTimerSwitch(statement) {
  if (isMethodStatement(statement, 'useFakeTimers')) return true
  if (isMethodStatement(statement, 'useRealTimers')) return false
  return undefined
}

/** Whether a beforeEach or beforeAll hook turns fake timers on (true) or off (false) for every test of its block. */
function getHookSwitch(statement) {
  const call = ts.isExpressionStatement(statement) ? statement.expression : undefined
  if (!call || !ts.isCallExpression(call) || !ts.isIdentifier(call.expression)) return undefined
  if (call.expression.text !== 'beforeEach' && call.expression.text !== 'beforeAll') return undefined
  const hook = call.arguments[0]
  if (!hook || !isFunction(hook) || !ts.isBlock(hook.body)) return undefined
  let found
  for (const one of hook.body.statements) found = getTimerSwitch(one) ?? found
  return found
}

/** Whether fake timers are on at node: the nearest block holding it that switches them before it, or by a hook, decides. */
function isOnFakeTimers(node) {
  for (let child = node, at = node.parent; at; child = at, at = at.parent) {
    if (!ts.isBlock(at) && !ts.isSourceFile(at)) continue
    let found
    for (const statement of at.statements) {
      if (statement === child) break
      found = getTimerSwitch(statement) ?? found
    }
    for (const statement of at.statements) found ??= getHookSwitch(statement)
    if (found !== undefined) return found
  }
  return false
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
  const kind = name.endsWith('x') ? ts.ScriptKind.TSX : ts.ScriptKind.TS
  const file = ts.createSourceFile(name, text, ts.ScriptTarget.Latest, true, kind)
  const timers = getTimerNames(file)
  const lines = []
  const flag = (node) => lines.push(file.getLineAndCharacterOfPosition(node.getStart(file)).line + 1)
  const visit = (node) => {
    if (ts.isCallExpression(node)) {
      const called = getCalledName(node)
      if (called === 'waitForTimeout' && !isZero(node.arguments[0])) flag(node)
      else if (timers.has(called) && node.arguments.length > 1 && !isZero(node.arguments[1]) && !isOnFakeTimers(node)) {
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

/** Runs main.go over the Go files; its exit status is 0, 1 for findings, or 2 when a file is not read. */
function checkGo(files) {
  if (files.length === 0) return 0
  const run = spawnSync('go', ['run', '.'], {
    cwd: HERE,
    env: { ...process.env, GOWORK: 'off' },
    input: files.map((file) => path.resolve(file)).join('\n'),
    encoding: 'utf8',
    maxBuffer: 1 << 28,
  })
  process.stdout.write(run.stdout.replaceAll(`${process.cwd()}/`, ''))
  process.stderr.write(run.stderr.replace(/^exit status \d+\n/m, ''))
  return run.status ?? 2
}

if (import.meta.url === pathToFileURL(process.argv[1] ?? '').href) {
  const files = listFiles(process.argv.slice(2)).filter((file) => fs.existsSync(file))
  let isFailed = false
  for (const file of files.filter((one) => !GO_TEST.test(one))) {
    for (const line of findScriptSleeps(fs.readFileSync(file, 'utf8'), file)) {
      console.log(`${file}:${line}: ${MESSAGE}`)
      isFailed = true
    }
  }
  const goStatus = checkGo(files.filter((one) => GO_TEST.test(one)))
  if (goStatus > 1) process.exit(goStatus)
  process.exit(isFailed || goStatus === 1 ? 1 : 0)
}
