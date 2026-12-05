import fs from 'node:fs'
import path from 'node:path'
import ts from 'typescript'
import { REPO_ROOT, failOnFindings, listTrackedFiles, requireMatches } from '../../../lib/graph.mjs'

const SCRIPT_FILE = /\.(?:ts|tsx|mts|cts|js|mjs|cjs)$/
const SKIPPED_TITLE_FUNCTIONS = new Set(['xit', 'xtest', 'xdescribe'])
const TEST_FUNCTIONS = new Set(['it', 'test', 'describe', 'suite'])

const isLiteralTitle = (node) => ts.isStringLiteralLike(node) || ts.isTemplateExpression(node)
const isFunction = (node) => ts.isArrowFunction(node) || ts.isFunctionExpression(node)
const ISSUE_REFERENCE = /#\d+/
const readStaticText = (node) =>
  ts.isStringLiteralLike(node)
    ? node.text
    : ts.isTemplateExpression(node)
      ? node.head.text + node.templateSpans.map((span) => span.literal.text).join('')
      : ''
const namesIssue = (call) => call.arguments.some((one) => ISSUE_REFERENCE.test(readStaticText(one)))
const isCondition = (node) => ts.isIfStatement(node) || ts.isSwitchStatement(node) || ts.isConditionalExpression(node)

/** The name of the last member of a callee, `describe` of `test.describe`. */
function getLastName(expression) {
  if (ts.isIdentifier(expression)) return expression.text
  if (ts.isPropertyAccessExpression(expression)) return expression.name.text
  return ''
}

/** Whether a callee is `skip.each` of a test function: `it.skip.each(table)`, which skips every row. */
function isSkipEach(callee) {
  return (
    ts.isPropertyAccessExpression(callee) &&
    callee.name.text === 'each' &&
    ts.isPropertyAccessExpression(callee.expression) &&
    callee.expression.name.text === 'skip' &&
    TEST_FUNCTIONS.has(getLastName(callee.expression.expression))
  )
}

/** Whether a call to `skip` takes no condition: nothing, a title, a function next to its arguments, or the constant true. */
function isUnconditionalSkip(call) {
  const [first] = call.arguments
  return !first || isLiteralTitle(first) || call.arguments.some(isFunction) || first.kind === ts.SyntaxKind.TrueKeyword
}

/**
 * The skips of a test file with no condition: an `xit`, `xtest` or `xdescribe`, and an `it.skip`, `test.skip`,
 * `describe.skip` or `suite.skip` that takes no condition, outside an if, a switch or a conditional expression.
 *
 * @param {string} file The path shown in a finding
 * @param {string} text The source of the file
 * @returns {Array<{ file: string, line: number, symbol: string }>}
 */
export function findBareSkips(file, text) {
  const kind = file.endsWith('x') ? ts.ScriptKind.TSX : ts.ScriptKind.TS
  const source = ts.createSourceFile(file, text, ts.ScriptTarget.Latest, true, kind)
  const findings = []
  const visit = (node, isGuarded) => {
    if (ts.isCallExpression(node)) {
      const callee = node.expression
      const name = getLastName(callee)
      const line = source.getLineAndCharacterOfPosition(node.getStart(source)).line + 1
      if (ts.isIdentifier(callee) && SKIPPED_TITLE_FUNCTIONS.has(name)) {
        findings.push({ file, line, symbol: `${name} skips a test with no condition` })
      } else if (ts.isCallExpression(callee) && isSkipEach(callee.expression) && namesIssue(node)) {
        findings.push({ file, line, symbol: `${getLastName(callee.expression.expression.expression)}.skip.each names an issue` })
      } else if (isSkipEach(callee)) {
        if (!isGuarded) findings.push({ file, line, symbol: `${getLastName(callee.expression.expression)}.skip.each skips a test with no condition` })
      } else if (ts.isPropertyAccessExpression(callee) && name === 'skip' && TEST_FUNCTIONS.has(getLastName(callee.expression))) {
        if (namesIssue(node)) findings.push({ file, line, symbol: `${getLastName(callee.expression)}.skip names an issue` })
        else if (!isGuarded && isUnconditionalSkip(node)) findings.push({ file, line, symbol: `${getLastName(callee.expression)}.skip skips a test with no condition` })
      }
    }
    const guarded = isGuarded || isCondition(node)
    ts.forEachChild(node, (child) => visit(child, guarded))
  }
  visit(source, false)
  return findings
}

export function verifyNoBareSkips() {
  const files = listTrackedFiles().filter((file) => SCRIPT_FILE.test(file) && !/\.d\.ts$/.test(file))
  requireMatches('Script files', files.length)
  const findings = files.flatMap((file) => findBareSkips(file, fs.readFileSync(path.join(REPO_ROOT, file), 'utf8')))
  failOnFindings('A TypeScript test is skipped with no condition: a skip waits on the machine, or the test is deleted', findings)
}

export const TEST_SKIP_VERIFIERS = [
  {
    id: 'no-bare-test-skip',
    scope: 'libs',
    module: 'testing',
    name: 'No TypeScript Test Is Skipped With No Condition',
    run: verifyNoBareSkips,
  },
]
