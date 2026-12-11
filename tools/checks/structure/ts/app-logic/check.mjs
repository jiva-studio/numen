import fs from 'node:fs'
import path from 'node:path'
import ts from 'typescript'
import {
  ARRAY_CALLBACK_METHODS,
  isNotShipped,
  listAppFiles,
  listWindows,
} from '../frontend-graph/check.mjs'
import { failOnFindings, listShippedFiles, requireMatches, REPO_ROOT } from '../../../lib/graph.mjs'
import { APP_MAX_INPUTS, findWideAppFunctions, walkScripts } from './app-inputs.mjs'
import {
  findFactoriesInScriptSetup,
  findNativeTitleAttributes,
  findPassThroughFactories,
} from './components.mjs'

export {
  APP_MAX_INPUTS,
  findFactoriesInScriptSetup,
  findNativeTitleAttributes,
  findPassThroughFactories,
  findWideAppFunctions,
}

const isStringPart = (node) => ts.isStringLiteralLike(node) || ts.isTemplateExpression(node)

/** Whether a node joins text with `+` where one side is a string literal or a template. */
const isTextConcatenation = (node) =>
  ts.isBinaryExpression(node) &&
  node.operatorToken.kind === ts.SyntaxKind.PlusToken &&
  (isStringPart(node.left) || isStringPart(node.right) || isTextConcatenation(node.left))

const ERROR_CLASSES = /^(?:\w*Error)$/

/** Whether some node inside `root`, `root` included, satisfies `test`. */
function contains(root, test) {
  let found = false
  const visit = (node) => {
    if (found) return
    if (test(node)) {
      found = true
      return
    }
    ts.forEachChild(node, visit)
  }
  visit(root)
  return found
}

/** Whether a node takes one way or another: `if`, `?:`, `try`, `&&`, `||`, `??` or an array method with a callback. */
function isDecision(node) {
  if (ts.isIfStatement(node) || ts.isConditionalExpression(node) || ts.isTryStatement(node))
    return true
  if (ts.isBinaryExpression(node)) {
    return [
      ts.SyntaxKind.AmpersandAmpersandToken,
      ts.SyntaxKind.BarBarToken,
      ts.SyntaxKind.QuestionQuestionToken,
    ].includes(node.operatorToken.kind)
  }
  return (
    ts.isCallExpression(node) &&
    ts.isPropertyAccessExpression(node.expression) &&
    ARRAY_CALLBACK_METHODS.has(node.expression.name.text) &&
    node.arguments.some((one) => ts.isArrowFunction(one) || ts.isFunctionExpression(one))
  )
}

/**
 * What the `app` layer of a window must not hold as logic: a text built with a template literal or `+`, an error
 * text, and a function given as a property of an object (an adapter) whose body makes a call and decides
 * over what it got. A text belongs in a words file, a decision in the slice that owns the data.
 *
 * @param {Array<{ file: string, text: string }>} files The files under `app/`, with their text
 * @returns {{ findings: Array<{ file: string, line: number, symbol: string }>, read: number }}
 */
export function findLogicInApp(files) {
  const findings = []
  const shipped = files.filter((one) => !isNotShipped(one.file))
  for (const { file, text } of shipped) {
    walkScripts(file, text, (source, lineOf) => {
      const visit = (node, parent) => {
        if (ts.isImportDeclaration(node) || ts.isExportDeclaration(node)) return
        if (ts.isTemplateExpression(node))
          findings.push({ file, line: lineOf(node), symbol: 'text built with a template literal' })
        if (isTextConcatenation(node) && !(parent && isTextConcatenation(parent))) {
          findings.push({ file, line: lineOf(node), symbol: 'text built by concatenation' })
        }
        if (
          ts.isNewExpression(node) &&
          ts.isIdentifier(node.expression) &&
          ERROR_CLASSES.test(node.expression.text) &&
          node.arguments?.[0] &&
          isStringPart(node.arguments[0])
        ) {
          findings.push({
            file,
            line: lineOf(node),
            symbol: `error text in ${node.expression.text}`,
          })
        }
        const closure =
          ts.isPropertyAssignment(node) &&
          (ts.isArrowFunction(node.initializer) || ts.isFunctionExpression(node.initializer))
            ? node.initializer
            : ts.isMethodDeclaration(node) && ts.isObjectLiteralExpression(node.parent)
              ? node
              : undefined
        if (
          closure &&
          closure.body &&
          contains(closure.body, ts.isCallExpression) &&
          contains(closure.body, isDecision)
        ) {
          findings.push({
            file,
            line: lineOf(node),
            symbol: `adapter function ${node.name.getText(source)} makes a call and decides`,
          })
        }
        ts.forEachChild(node, (child) => visit(child, node))
      }
      visit(source, undefined)
    })
  }
  return { findings, read: shipped.length }
}

const SOURCE_FILE = /\.(ts|vue)$/

/** Tracked source files of the windows, libraries and plugin frontends that ship, with their text. */
function listSourceFiles() {
  return listShippedFiles(['apps', 'libs', 'plugins'])
    .filter(
      (file) =>
        SOURCE_FILE.test(file) &&
        !file.endsWith('.d.ts') &&
        !file.split('/').includes('node_modules') &&
        /(^|\/)(src|frontend)\//.test(file),
    )
    .map((file) => ({ file, text: fs.readFileSync(path.join(REPO_ROOT, file), 'utf8') }))
}

export function verifyAppHoldsNoLogic() {
  const findings = []
  let read = 0
  for (const root of listWindows(REPO_ROOT)) {
    const one = findLogicInApp(listAppFiles(root))
    findings.push(...one.findings)
    read += one.read
  }
  requireMatches('Source files of the app layers of the windows', read)
  failOnFindings(
    'The app layer of a window builds text or holds an adapter function that calls and decides',
    findings,
  )
}

export function verifyScriptSetupHoldsNoFactories() {
  const one = findFactoriesInScriptSetup(listSourceFiles())
  requireMatches('Components with a <script setup>', one.read)
  failOnFindings(
    'A <script setup> calls a create function or holds an async function',
    one.findings,
  )
}

export function verifyAppFunctionsTakeConcreteInputs() {
  const findings = []
  let read = 0
  for (const root of listWindows(REPO_ROOT)) {
    const one = findWideAppFunctions(listAppFiles(root))
    findings.push(...one.findings)
    read += one.read
  }
  requireMatches('Source files of the app layers', read)
  failOnFindings(
    'A function of the app layer takes more than eight inputs, or the whole result of another function',
    findings,
  )
}

export function verifyNoPassThroughFactory() {
  const one = findPassThroughFactories(listSourceFiles())
  requireMatches('create functions', one.read)
  failOnFindings('A create function only copies fields of its parameter', one.findings)
}

export function verifyNoNativeTitleAttribute() {
  const one = findNativeTitleAttributes(listSourceFiles())
  requireMatches('Component templates', one.read)
  failOnFindings('A component template carries a native title attribute', one.findings)
}

export const APP_LOGIC_VERIFIERS = [
  {
    id: 'app-holds-no-logic',
    scope: 'apps',
    module: 'boundary',
    name: 'The app Layer of a Window Builds No Text and Gives No Adapter Function That Calls and Decides',
    run: verifyAppHoldsNoLogic,
  },
  {
    id: 'app-takes-concrete-inputs',
    scope: 'apps',
    module: 'boundary',
    name: 'A Function of the app Layer of a Window Takes at Most Eight Inputs, and None Is the Whole Result of Another Function',
    run: verifyAppFunctionsTakeConcreteInputs,
  },
  {
    id: 'script-setup-holds-no-factory',
    scope: 'libs',
    module: 'boundary',
    name: 'A <script setup> Calls No create Function and Holds No async Function',
    run: verifyScriptSetupHoldsNoFactories,
  },
  {
    id: 'no-pass-through-factory',
    scope: 'libs',
    module: 'boundary',
    name: 'A create Function Does More Than Copy Fields of Its Parameter Into the Object It Returns',
    run: verifyNoPassThroughFactory,
  },
  {
    id: 'no-native-title-attribute',
    scope: 'libs',
    module: 'ui',
    name: 'No Component Template Carries a Native HTML title Attribute',
    run: verifyNoNativeTitleAttribute,
  },
]
