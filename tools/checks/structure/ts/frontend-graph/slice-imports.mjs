import fs from 'node:fs'
import path from 'node:path'
import ts from 'typescript'
import { REPO_ROOT, failOnFindings, requireMatches } from '../../../lib/graph.mjs'
import { isNotShipped, listWindows, readScriptText } from './app-rules.mjs'

/** The names a window's `app` layer may take from a page: a page that is made (`create<Name>Page`). A component may also be drawn by a component of `app`. */
const PAGE_NAME = /^create[A-Z]\w*Page$/
const COMPONENT_NAME = /^[A-Z]\w*$/

/** The page specifiers: `@/pages/...` as the windows write it. */
const isPageSpecifier = (specifier) => /^@\/pages(?:\/|$)/.test(specifier)

/**
 * The imports of `pages` that a layer below it or `app` must not make. `entities` and `features` import no page. `app`
 * composes pages, so it takes a page's `create<Name>Page`, and a component of `app` draws a page's component, never a state a page owns
 * for the window (a `use<Name>` composable, a store, a list).
 *
 * @param {Array<{ file: string, text: string }>} files Shipped files under `src/`, with their text
 * @returns {{ findings: Array<{ file: string, line: number, symbol: string }>, read: number }}
 */
export function findPageImports(files) {
  const findings = []
  const shipped = files.filter((one) => !isNotShipped(one.file))
  for (const { file, text } of shipped) {
    const layer = /\/src\/(\w+)\//.exec(`/${file}`)?.[1]
    if (!layer || !['entities', 'features', 'app', 'shared'].includes(layer)) continue
    const source = ts.createSourceFile(
      file,
      readScriptText(file, text),
      ts.ScriptTarget.Latest,
      true,
      ts.ScriptKind.TS,
    )
    for (const statement of source.statements) {
      const isImport = ts.isImportDeclaration(statement)
      const isReExport = ts.isExportDeclaration(statement) && statement.moduleSpecifier
      if (!isImport && !isReExport) continue
      const specifier = statement.moduleSpecifier.text
      if (!isPageSpecifier(specifier)) continue
      const line = source.getLineAndCharacterOfPosition(statement.getStart(source)).line + 1
      if (layer !== 'app') {
        findings.push({ file, line, symbol: `${layer} imports ${specifier}` })
        continue
      }
      const clause = isImport ? statement.importClause : statement.exportClause
      const named = clause?.namedBindings ?? clause
      const names =
        named && ts.isNamedImports(named)
          ? named.elements.map((one) => (one.propertyName ?? one.name).text)
          : named && ts.isNamedExports(named)
            ? named.elements.map((one) => (one.propertyName ?? one.name).text)
            : []
      if (clause === undefined || (isImport && clause.name === undefined && names.length === 0)) {
        findings.push({ file, line, symbol: `app imports ${specifier} as a whole` })
        continue
      }
      const isComponent = file.endsWith('.vue')
      for (const name of names.filter(
        (one) => !PAGE_NAME.test(one) && !(isComponent && COMPONENT_NAME.test(one)),
      ))
        findings.push({ file, line, symbol: `app takes ${name} from ${specifier}` })
    }
  }
  return { findings, read: shipped.length }
}

/**
 * The deep slice imports of the test support (`src/testing`): `@/<layer>/<slice>/<more>`. Test support reaches a slice
 * through its index, as the code it supports does; a re-export of a deep path from `testing` would launder it.
 *
 * @param {Array<{ file: string, text: string }>} files The files under `src/testing/`, with their text
 * @returns {{ findings: Array<{ file: string, line: number, symbol: string }>, read: number }}
 */
export function findDeepSliceImports(files) {
  const findings = []
  for (const { file, text } of files) {
    const source = ts.createSourceFile(file, text, ts.ScriptTarget.Latest, true, ts.ScriptKind.TS)
    for (const statement of source.statements) {
      if (
        !(ts.isImportDeclaration(statement) || ts.isExportDeclaration(statement)) ||
        !statement.moduleSpecifier
      )
        continue
      const specifier = statement.moduleSpecifier.text
      if (/^@\/(?:entities|features|pages)\/[^/]+\/.+/.test(specifier)) {
        findings.push({
          file,
          line: source.getLineAndCharacterOfPosition(statement.getStart(source)).line + 1,
          symbol: `${specifier} is not the index of a slice`,
        })
      }
    }
  }
  return { findings, read: files.length }
}

function listLayerFiles(root, layer) {
  const out = []
  const walk = (dir) => {
    if (!fs.existsSync(path.join(REPO_ROOT, dir))) return
    for (const entry of fs.readdirSync(path.join(REPO_ROOT, dir), { withFileTypes: true })) {
      const next = path.posix.join(dir, entry.name)
      if (entry.isDirectory()) walk(next)
      else if (/\.(ts|vue)$/.test(entry.name))
        out.push({ file: next, text: fs.readFileSync(path.join(REPO_ROOT, next), 'utf8') })
    }
  }
  walk(path.posix.join(root, layer))
  return out
}

export function verifyPagesAreComposedNotConsumed() {
  const findings = []
  let read = 0
  for (const root of listWindows(REPO_ROOT)) {
    const files = ['app', 'features', 'entities', 'shared'].flatMap((layer) =>
      listLayerFiles(root, layer),
    )
    const one = findPageImports(files)
    findings.push(...one.findings)
    read += one.read
  }
  requireMatches('Source files below and in the app layers', read)
  failOnFindings(
    'A layer below pages imports a page, or app takes more than a page it composes',
    findings,
  )
}

export function verifyTestingReachesSlicesByIndex() {
  const findings = []
  let read = 0
  for (const root of listWindows(REPO_ROOT)) {
    const one = findDeepSliceImports(listLayerFiles(root, 'testing'))
    findings.push(...one.findings)
    read += one.read
  }
  requireMatches('Files of the test support', read)
  failOnFindings('The test support imports a slice by a deep path', findings)
}
