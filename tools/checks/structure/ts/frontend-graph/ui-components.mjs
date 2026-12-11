import fs from 'node:fs'
import path from 'node:path'
import { parse as parseVue } from '@vue/compiler-sfc'
import ts from 'typescript'
import { REPO_ROOT, failOnFindings, listTrackedFiles, requireMatches } from '../../../lib/graph.mjs'
import { getCalledName, isFunctionNode, isNotShipped } from './app-rules.mjs'

/** The calls a component below a `ui` folder must not make: a listener, a timer or a request guard belongs in `model`. */
const UI_COMPONENT_FORBIDDEN_CALLS = new Set([
  'addEventListener',
  'removeEventListener',
  'createRequestGuard',
  'setTimeout',
  'setInterval',
  'clearTimeout',
  'clearInterval',
  'requestAnimationFrame',
])

/** Methods of built-in values that compute a value and reach no service; calling one on a prop reads the prop. */
const PURE_VALUE_METHODS = new Set([
  'map',
  'filter',
  'find',
  'findIndex',
  'findLast',
  'some',
  'every',
  'reduce',
  'flatMap',
  'flat',
  'slice',
  'concat',
  'join',
  'includes',
  'indexOf',
  'lastIndexOf',
  'at',
  'keys',
  'values',
  'entries',
  'toSorted',
  'toReversed',
  'toSpliced',
  'with',
  'toString',
  'toFixed',
  'toLocaleString',
  'toLocaleDateString',
  'toLocaleTimeString',
  'toISOString',
  'getTime',
  'startsWith',
  'endsWith',
  'trim',
  'trimStart',
  'trimEnd',
  'split',
  'replace',
  'replaceAll',
  'toLowerCase',
  'toUpperCase',
  'padStart',
  'padEnd',
  'charAt',
  'substring',
  'has',
  'get',
  'localeCompare',
  'match',
  'test',
])

/** The folders that hold the source of a package; the path after one of them is the path inside the package. */
const SOURCE_FOLDERS = ['src', 'frontend']

/** Whether a file is a shipped Vue component below a folder named `ui` inside its package, in any layer (window, library, plugin). */
export function isUiComponent(file) {
  if (!file.endsWith('.vue') || isNotShipped(file)) return false
  const parts = file.split('/').slice(0, -1)
  const at = parts.findIndex((name) => SOURCE_FOLDERS.includes(name))
  return at >= 0 && parts.slice(at + 1).includes('ui')
}

/** The text of the script blocks of a component, padded with blank lines so a node keeps its line of the file. */
function readScriptWithLines(file, text) {
  const { descriptor } = parseVue(text, { filename: file })
  return [descriptor.script, descriptor.scriptSetup]
    .filter(Boolean)
    .sort((a, b) => a.loc.start.offset - b.loc.start.offset)
    .map((block) => '\n'.repeat(block.loc.start.line - 1) + block.content)
    .join('\n')
}

/** The name a function is declared or assigned under, or undefined for an anonymous one. */
function getFunctionName(node) {
  if (node.name && ts.isIdentifier(node.name)) return node.name.text
  const parent = node.parent
  if (
    parent &&
    (ts.isVariableDeclaration(parent) || ts.isPropertyAssignment(parent)) &&
    ts.isIdentifier(parent.name)
  )
    return parent.name.text
  return undefined
}

/** Whether a name is an event handler's: `onOpen`, `handleClose`. */
const isHandlerName = (name) => name !== undefined && /^(on|handle)[A-Z]/.test(name)

/** The identifier a chain of property and element accesses starts at, or undefined when the chain crosses a call. */
function getChainRoot(node) {
  let cur = node
  while (
    ts.isPropertyAccessExpression(cur) ||
    ts.isElementAccessExpression(cur) ||
    ts.isNonNullExpression(cur) ||
    ts.isParenthesizedExpression(cur)
  ) {
    cur = cur.expression
  }
  return ts.isIdentifier(cur) ? cur.text : undefined
}

/** Whether an expression holds the props: `defineProps(...)`, `withDefaults(defineProps(...), ...)`, `toRefs(props)` or a part of a known prop name. */
function isPropsSource(node, names) {
  if (ts.isCallExpression(node) && ts.isIdentifier(node.expression)) {
    const callee = node.expression.text
    if (callee === 'defineProps') return true
    if (callee === 'withDefaults' || callee === 'toRefs')
      return node.arguments.some((one) => isPropsSource(one, names))
    return false
  }
  const root = getChainRoot(node)
  return root !== undefined && names.has(root)
}

/** The names that hold the props or a value read from them (`props`, destructured props, aliases), found in source order. */
function collectPropNames(source) {
  return collectPropBindings(source).names
}

/** The names that hold the props, as a set of names and as the identifiers that declare them. */
function collectPropBindings(source) {
  const names = new Set()
  const nodes = new Set()
  const visit = (node) => {
    if (
      ts.isVariableDeclaration(node) &&
      node.initializer &&
      isPropsSource(node.initializer, names)
    ) {
      listBoundIdentifiers(node.name).forEach((one) => {
        names.add(one.text)
        nodes.add(one)
      })
    }
    ts.forEachChild(node, visit)
  }
  visit(source)
  return { names, nodes }
}

/**
 * What a component below a `ui` folder (in a window, a library or a plugin frontend) must not hold, because it belongs
 * in `model`: an `async` function, `await`, `.then(`, `try`, a listener, a timer or a request guard, and a call on a
 * value read from the props (`props.load()`, a destructured prop, an alias of one) outside an event handler, a
 * function named `on<Name>` or `handle<Name>`. `props.mount(...)`, which mounts an external view into a DOM element
 * ref, and the methods of built-in values (`props.items.map(...)`) are not service calls.
 *
 * @param {Array<{ file: string, text: string }>} files The files to read, with their text
 * @returns {{ findings: Array<{ file: string, line: number, symbol: string }>, read: number }}
 */
export function findUiComponentSideEffects(files) {
  const findings = []
  const shipped = files.filter((one) => isUiComponent(one.file))
  for (const { file, text } of shipped) {
    const source = ts.createSourceFile(
      file,
      readScriptWithLines(file, text),
      ts.ScriptTarget.Latest,
      true,
      ts.ScriptKind.TS,
    )
    const add = (node, symbol) =>
      findings.push({
        file,
        line: source.getLineAndCharacterOfPosition(node.getStart(source)).line + 1,
        symbol,
      })
    const propNames = collectPropNames(source)
    const visit = (node, inHandler) => {
      if (
        isFunctionNode(node) &&
        node.modifiers?.some((one) => one.kind === ts.SyntaxKind.AsyncKeyword)
      )
        add(node, 'an async function in a ui component')
      if (ts.isAwaitExpression(node)) add(node, 'await in a ui component')
      if (ts.isTryStatement(node)) add(node, 'try in a ui component')
      if (ts.isCallExpression(node)) {
        const name = getCalledName(node)
        if (name && UI_COMPONENT_FORBIDDEN_CALLS.has(name))
          add(node, `calls ${name} in a ui component`)
        if (name === 'then' && ts.isPropertyAccessExpression(node.expression))
          add(node, 'calls then in a ui component')
        const root = getChainRoot(node.expression)
        const method = ts.isPropertyAccessExpression(node.expression)
          ? node.expression.name.text
          : undefined
        const isExempt =
          method !== undefined && (method === 'mount' || PURE_VALUE_METHODS.has(method))
        if (root !== undefined && propNames.has(root) && !inHandler && !isExempt) {
          add(
            node,
            `calls ${method ? `${root}.${method}` : root} on a prop outside an event handler`,
          )
        }
      }
      const next = isFunctionNode(node)
        ? inHandler || isHandlerName(getFunctionName(node))
        : inHandler
      ts.forEachChild(node, (child) => visit(child, next))
    }
    visit(source, false)
  }
  return { findings, read: shipped.length }
}

export function verifyUiComponentsAreHumble() {
  const files = listTrackedFiles()
    .filter((file) => /^(apps|libs|plugins)\//.test(file) && isUiComponent(file))
    .map((file) => ({ file, text: fs.readFileSync(path.join(REPO_ROOT, file), 'utf8') }))
  const { findings, read } = findUiComponentSideEffects(files)
  requireMatches('Components below ui folders', read)
  failOnFindings(
    'A component below a ui folder holds async code, a try, a listener, a timer or a call on a prop outside an event handler',
    findings,
  )
}

/** The methods that classify a string by its shape and return a verdict or the pieces that match. */
const STRING_CLASSIFIERS = new Set(['startsWith', 'endsWith', 'match', 'matchAll'])

/** The identifier a value starts at, through property and element accesses, assertions and calls of methods on it. */
function getValueRoot(node) {
  let cur = node
  for (;;) {
    if (
      ts.isPropertyAccessExpression(cur) ||
      ts.isElementAccessExpression(cur) ||
      ts.isNonNullExpression(cur) ||
      ts.isParenthesizedExpression(cur) ||
      ts.isAsExpression(cur)
    ) {
      cur = cur.expression
    } else if (ts.isCallExpression(cur) && ts.isPropertyAccessExpression(cur.expression)) {
      cur = cur.expression.expression
    } else {
      return ts.isIdentifier(cur) ? cur : undefined
    }
  }
}

/** The identifiers a parameter or a variable binds, from an identifier or a destructuring pattern. */
function listBoundIdentifiers(name) {
  if (ts.isIdentifier(name)) return [name]
  return name.elements.flatMap((one) =>
    ts.isBindingElement(one) ? listBoundIdentifiers(one.name) : [],
  )
}

/** The identifiers that a scope node declares by name: its parameters, variables, functions and classes. */
function listScopeDeclarations(scope) {
  const declared = []
  const declareList = (list) => {
    if (list && ts.isVariableDeclarationList(list))
      list.declarations.forEach((one) => declared.push(...listBoundIdentifiers(one.name)))
  }
  if (
    ts.isSourceFile(scope) ||
    ts.isBlock(scope) ||
    ts.isModuleBlock(scope) ||
    ts.isCaseClause(scope) ||
    ts.isDefaultClause(scope)
  ) {
    for (const statement of scope.statements) {
      if (ts.isVariableStatement(statement)) declareList(statement.declarationList)
      else if (
        (ts.isFunctionDeclaration(statement) || ts.isClassDeclaration(statement)) &&
        statement.name
      )
        declared.push(statement.name)
    }
  } else if (ts.isFunctionLike(scope)) {
    scope.parameters.forEach((one) => declared.push(...listBoundIdentifiers(one.name)))
  } else if (ts.isForStatement(scope) || ts.isForInStatement(scope) || ts.isForOfStatement(scope)) {
    declareList(scope.initializer)
  } else if (ts.isCatchClause(scope) && scope.variableDeclaration) {
    declared.push(...listBoundIdentifiers(scope.variableDeclaration.name))
  }
  return declared
}

/** The identifier that declares the name a use refers to, through the scopes that enclose the use, if the script declares it. */
function findBinding(use) {
  for (let scope = use.parent; scope; scope = scope.parent) {
    const binding = listScopeDeclarations(scope).find((one) => one.text === use.text)
    if (binding) return binding
  }
  return undefined
}

/** The functions of a script by the identifier that declares them or the variable they are assigned to. */
function mapLocalFunctions(source) {
  const functions = new Map()
  const visit = (node) => {
    if (ts.isFunctionDeclaration(node) && node.name) functions.set(node.name, node)
    if (
      ts.isVariableDeclaration(node) &&
      ts.isIdentifier(node.name) &&
      node.initializer &&
      isFunctionNode(node.initializer)
    )
      functions.set(node.name, node.initializer)
    ts.forEachChild(node, visit)
  }
  visit(source)
  return functions
}

/**
 * Whether a value holds a prop or a value derived from one. The names are tracked as the declarations that bind them,
 * so a name counts only in the scope that binds it to a prop: the prop declarations, the variables assigned from them,
 * the parameters of a callback given to a method of such a value, and the parameters of a function of the script that
 * is called with such a value. A function imported from elsewhere is not followed.
 */
function collectDerivedNames(source) {
  const derived = new Set(collectPropBindings(source).nodes)
  const functions = mapLocalFunctions(source)
  const add = (name) => {
    const before = derived.size
    listBoundIdentifiers(name).forEach((one) => derived.add(one))
    return derived.size !== before
  }
  const isDerived = (node) => {
    const root = getValueRoot(node)
    const binding = root && findBinding(root)
    return binding !== undefined && derived.has(binding)
  }
  let changed = true
  while (changed) {
    changed = false
    const visit = (node) => {
      if (ts.isVariableDeclaration(node) && node.initializer && isDerived(node.initializer))
        changed = add(node.name) || changed
      if (ts.isCallExpression(node)) {
        if (
          ts.isPropertyAccessExpression(node.expression) &&
          isDerived(node.expression.expression)
        ) {
          for (const arg of node.arguments) {
            if (isFunctionNode(arg))
              arg.parameters.forEach((one) => (changed = add(one.name) || changed))
          }
        }
        const binding = ts.isIdentifier(node.expression) ? findBinding(node.expression) : undefined
        const callee = binding && functions.get(binding)
        if (callee) {
          node.arguments.forEach((arg, at) => {
            const param = callee.parameters[at]
            if (param && isDerived(arg)) changed = add(param.name) || changed
          })
        }
      }
      ts.forEachChild(node, visit)
    }
    visit(source)
  }
  return isDerived
}

const unwrapExpression = (node) =>
  ts.isParenthesizedExpression(node) || ts.isAsExpression(node) || ts.isSatisfiesExpression(node)
    ? unwrapExpression(node.expression)
    : node

/** Whether the pieces of a `split` are picked one by one: an index, a destructuring or `at`, instead of kept whole. */
function isSplitPicked(call) {
  const parent = call.parent
  if (ts.isElementAccessExpression(parent) && parent.expression === call) return true
  if (
    ts.isVariableDeclaration(parent) &&
    parent.initializer === call &&
    ts.isArrayBindingPattern(parent.name)
  )
    return true
  return (
    ts.isPropertyAccessExpression(parent) && parent.expression === call && parent.name.text === 'at'
  )
}

/**
 * The rules over strings that a component below a `ui` folder holds in its script: `startsWith`, `endsWith`,
 * `match`, `matchAll` or `RegExp.test` on a prop or a value derived from one, a `split` of such a value whose pieces
 * are picked by index or by destructuring, and `.includes` over an array literal of two or more strings. A value is
 * derived when it is assigned from a prop, is the parameter of a callback given to a method of one, or is the
 * parameter of a function of the script that is called with one. A text that is only formatted for display (a split
 * whose pieces are kept whole, mapped, sliced or joined) is no rule, and a function imported from `lib` is not read.
 *
 * @param {Array<{ file: string, text: string }>} files The files to read, with their text
 * @returns {{ findings: Array<{ file: string, line: number, symbol: string }>, read: number }}
 */
export function findStringRulesInUiComponents(files) {
  const findings = []
  const shipped = files.filter((one) => isUiComponent(one.file))
  for (const { file, text } of shipped) {
    const source = ts.createSourceFile(
      file,
      readScriptWithLines(file, text),
      ts.ScriptTarget.Latest,
      true,
      ts.ScriptKind.TS,
    )
    const add = (node, symbol) =>
      findings.push({
        file,
        line: source.getLineAndCharacterOfPosition(node.getStart(source)).line + 1,
        symbol,
      })
    const isDerived = collectDerivedNames(source)
    const visit = (node) => {
      if (ts.isCallExpression(node) && ts.isPropertyAccessExpression(node.expression)) {
        const method = node.expression.name.text
        const receiver = unwrapExpression(node.expression.expression)
        if (STRING_CLASSIFIERS.has(method) && isDerived(receiver))
          add(node, `calls ${method} on a prop or a value derived from one`)
        if (method === 'split' && isDerived(receiver) && isSplitPicked(node))
          add(node, 'picks a piece of a split of a prop or a value derived from one')
        const isRegExp =
          ts.isRegularExpressionLiteral(receiver) ||
          (ts.isNewExpression(receiver) &&
            ts.isIdentifier(receiver.expression) &&
            receiver.expression.text === 'RegExp')
        if (method === 'test' && isRegExp && node.arguments[0] && isDerived(node.arguments[0]))
          add(node, 'tests a prop or a value derived from one with a RegExp')
        if (
          method === 'includes' &&
          ts.isArrayLiteralExpression(receiver) &&
          receiver.elements.filter(ts.isStringLiteralLike).length >= 2
        )
          add(node, 'calls includes over a list of strings')
      }
      ts.forEachChild(node, visit)
    }
    visit(source)
  }
  return { findings, read: shipped.length }
}

export function verifyUiComponentsHoldNoStringRules() {
  const files = listTrackedFiles()
    .filter((file) => /^(apps|libs|plugins)\//.test(file) && isUiComponent(file))
    .map((file) => ({ file, text: fs.readFileSync(path.join(REPO_ROOT, file), 'utf8') }))
  const { findings, read } = findStringRulesInUiComponents(files)
  requireMatches('Components below ui folders', read)
  failOnFindings(
    'A component below a ui folder classifies a prop by the shape of its text or asks a list of strings about a value',
    findings,
  )
}
