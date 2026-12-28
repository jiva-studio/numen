import fs from 'node:fs'
import path from 'node:path'
import ts from 'typescript'
import { readPluginManifests } from '../../../../shared/manifests.mjs'
import { GO_MODULE_ROOT, REPO_ROOT, failOnFindings, getGoReferences, listScripts, listTrackedFiles, readSourceText, requireMatches } from '../../../lib/graph.mjs'
import { readTemplateLiterals } from '../plugin-names/check.mjs'

const PLUGINS_DIR = path.join(REPO_ROOT, 'plugins')

const FRONTEND_SOURCE = /^(?!.*\.(test|spec)\.).*\.(ts|tsx|vue|js)$/

/** The methods of `register` that give the window a tab. */
const TAB_REGISTRATIONS = ['addTabKind', 'addReader']

/** The prefix of the kind of a tab that a reader opens; the frontend registers the reader under the rest. */
const READER_PREFIX = 'reader:'

/** The setting types whose values the host reads for the plugin. */
const HOST_READ_TYPES = ['connections', 'slots']

const isRegister = (node) => (ts.isIdentifier(node) && node.text === 'register') || (ts.isPropertyAccessExpression(node) && node.name.text === 'register')

const isTabRegistration = (node) =>
  ts.isCallExpression(node) &&
  ts.isPropertyAccessExpression(node.expression) &&
  TAB_REGISTRATIONS.includes(node.expression.name.text) &&
  isRegister(node.expression.expression)

const hasTabRegistration = (node) => isTabRegistration(node) || ts.forEachChild(node, hasTabRegistration) === true

/**
 * What a frontend file holds, read from its syntax trees: whether a script calls `register.addTabKind` or
 * `register.addReader`, and the string literals of its scripts and its template.
 *
 * @returns {{ hasTab: boolean, literals: string[] }}
 */
export function readFrontendSource(file, text) {
  const literals = [...readSourceText(file, text).literals, ...(file.endsWith('.vue') ? readTemplateLiterals(text) : [])]
  return {
    hasTab: listScripts(file, text).some((one) => hasTabRegistration(ts.createSourceFile(one.file, one.content, ts.ScriptTarget.Latest, true))),
    literals: literals.map((one) => one.value),
  }
}

const hasTabs = ({ frontend }) => frontend.some((source) => source.hasTab)

const createFinding = (name, symbol) => ({ file: `plugins/${name}/manifest.json`, line: 1, symbol })

/**
 * The plugins whose frontend registers a tab and whose manifest declares none, and the declared tab kinds the frontend does not name.
 *
 * @param {Array<{ name: string, document: object, frontend: Array<{ hasTab: boolean, literals: string[] }> }>} plugins The folder, the manifest and the frontend files of each plugin
 * @returns {Array<{ file: string, line: number, symbol: string }>}
 */
export function findTabMismatches(plugins) {
  return plugins.filter(hasTabs).flatMap(({ name, document, frontend }) => {
    const kinds = (document.contributes?.tabKinds ?? []).map((one) => one.kind)
    if (kinds.length === 0) return [createFinding(name, 'declares no contributes.tabKinds, and the frontend registers a tab')]
    const literals = new Set(frontend.flatMap((source) => source.literals))
    return kinds
      .filter((kind) => !literals.has(kind.replace(READER_PREFIX, '')))
      .map((kind) => createFinding(name, `declares the tab kind ${kind}, which the frontend does not register`))
  })
}

/**
 * The settings no string literal of the plugin names and no condition of a trigger or a handler reads.
 *
 * @param {Array<{ name: string, document: object, literals: Set<string> }>} plugins The folder, the manifest and the string literals of the files each plugin is built from
 * @returns {Array<{ file: string, line: number, symbol: string }>}
 */
export function findUnreadSettings(plugins) {
  return plugins.flatMap(({ name, document, literals }) => {
    const { triggers = [], handlers = [] } = document.contributes ?? {}
    const conditions = [...triggers, ...handlers].map((one) => one.when ?? '')
    return (document.settings ?? [])
      .filter(({ type }) => !HOST_READ_TYPES.includes(type))
      .filter(({ key }) => !conditions.some((condition) => condition.includes(`config.${document.id}.${key}`)))
      .filter(({ key }) => !literals.has(key))
      .map(({ key }) => createFinding(name, `declares the setting ${key}, which nothing the plugin is built from reads`))
  })
}

/**
 * The Go files a backend is built from: those below its folder, and those of each package of the repository they import, at any depth of imports.
 *
 * @param {string} backend The folder of the backend, from the repository root
 * @param {string[]} files The Go files of the repository that are no test
 * @param {(file: string) => string[]} readImports The import paths of a file
 */
export function listBackendFiles(backend, files, readImports) {
  const found = files.filter((file) => file.startsWith(`${backend}/`))
  const seen = new Set()
  for (const file of found) {
    for (const imported of readImports(file)) {
      if (!imported.startsWith(GO_MODULE_ROOT) || seen.has(imported)) continue
      seen.add(imported)
      const dir = imported.slice(GO_MODULE_ROOT.length)
      if (dir.startsWith(`${backend}/`) || dir === backend) continue
      found.push(...files.filter((one) => path.posix.dirname(one) === dir))
    }
  }
  return found
}

const readText = (file) => fs.readFileSync(path.join(REPO_ROOT, file), 'utf8')

const readFrontendFile = (file) => readFrontendSource(file, readText(file))

const listFrontendFiles = (name, files) => files.filter((file) => file.startsWith(`plugins/${name}/frontend/`) && FRONTEND_SOURCE.test(path.posix.basename(file)))

export function verifyTabsAreDeclared() {
  const files = listTrackedFiles()
  const plugins = readPluginManifests(PLUGINS_DIR).map((one) => ({ ...one, frontend: listFrontendFiles(one.name, files).map(readFrontendFile) }))
  requireMatches('Plugins that register a tab', plugins.filter(hasTabs).length)
  failOnFindings('The tab kinds of a manifest are not the ones the frontend registers', findTabMismatches(plugins))
}

export function verifySettingsAreRead() {
  const files = listTrackedFiles()
  const goFiles = files.filter((file) => file.endsWith('.go') && !file.endsWith('_test.go'))
  const references = new Map()
  const readGoFile = (file) => {
    if (!references.has(file)) references.set(file, getGoReferences(readText(file)))
    return references.get(file)
  }
  const readImports = (file) => readGoFile(file).imports.map((one) => one.value)
  const readLiterals = (file) => readGoFile(file).literals.map((one) => one.value)
  const plugins = readPluginManifests(PLUGINS_DIR).map((one) => ({
    ...one,
    literals: new Set([
      ...listBackendFiles(`plugins/${one.name}/backend`, goFiles, readImports).flatMap(readLiterals),
      ...listFrontendFiles(one.name, files).flatMap((file) => readFrontendFile(file).literals),
    ]),
  }))
  requireMatches('Settings of plugins', plugins.flatMap((one) => one.document.settings ?? []).length)
  failOnFindings('A plugin declares a setting it does not read', findUnreadSettings(plugins))
}

export const PLUGIN_DECLARATION_VERIFIERS = [
  {
    id: 'registered-tabs-are-declared',
    scope: 'plugins',
    module: 'plugins',
    name: 'A Plugin Whose Frontend Registers Tabs Declares Their Kinds, and Registers Each Kind It Declares',
    run: verifyTabsAreDeclared,
  },
  {
    id: 'declared-settings-are-read',
    scope: 'plugins',
    module: 'plugins',
    name: 'Every Setting a Plugin Declares Is Read by the Plugin',
    run: verifySettingsAreRead,
  },
]
