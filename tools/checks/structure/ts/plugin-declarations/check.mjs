import fs from 'node:fs'
import path from 'node:path'
import { readPluginManifests } from '../../../../shared/manifests.mjs'
import { GO_MODULE_ROOT, REPO_ROOT, failOnFindings, getGoReferences, listTrackedFiles, requireMatches } from '../../../lib/graph.mjs'

const PLUGINS_DIR = path.join(REPO_ROOT, 'plugins')

const FRONTEND_SOURCE = /^(?!.*\.(test|spec)\.).*\.(ts|tsx|vue|js)$/

const TAB_REGISTRATION = /\bregister\.(addTabKind|addReader)\b/

/** The prefix of the kind of a tab that a reader opens; the frontend registers the reader under the rest. */
const READER_PREFIX = 'reader:'

/** The setting types whose values the host reads for the plugin. */
const HOST_READ_TYPES = ['connections', 'slots']

const isNamedIn = (source, name) => ['"', "'", '`'].some((quote) => source.includes(quote + name + quote))

const hasTabs = ({ frontend }) => frontend.some((source) => TAB_REGISTRATION.test(source))

const createFinding = (name, symbol) => ({ file: `plugins/${name}/manifest.json`, line: 1, symbol })

/**
 * The plugins whose frontend registers a tab and whose manifest declares none, and the declared tab kinds the frontend does not name.
 *
 * @param {Array<{ name: string, document: object, frontend: string[] }>} plugins The folder, the manifest and the frontend sources of each plugin
 * @returns {Array<{ file: string, line: number, symbol: string }>}
 */
export function findTabMismatches(plugins) {
  return plugins.filter(hasTabs).flatMap(({ name, document, frontend }) => {
    const kinds = (document.contributes?.tabKinds ?? []).map((one) => one.kind)
    if (kinds.length === 0) return [createFinding(name, 'declares no contributes.tabKinds, and the frontend registers a tab')]
    const source = frontend.join('\n')
    return kinds
      .filter((kind) => !['"', "'"].some((quote) => source.includes(quote + kind.replace(READER_PREFIX, '') + quote)))
      .map((kind) => createFinding(name, `declares the tab kind ${kind}, which the frontend does not register`))
  })
}

/**
 * The settings no source of the plugin names and no condition of a trigger or a handler reads.
 *
 * @param {Array<{ name: string, document: object, sources: string[] }>} plugins The folder, the manifest and the sources each plugin is built from
 * @returns {Array<{ file: string, line: number, symbol: string }>}
 */
export function findUnreadSettings(plugins) {
  return plugins.flatMap(({ name, document, sources }) => {
    const { triggers = [], handlers = [] } = document.contributes ?? {}
    const conditions = [...triggers, ...handlers].map((one) => one.when ?? '')
    return (document.settings ?? [])
      .filter(({ type }) => !HOST_READ_TYPES.includes(type))
      .filter(({ key }) => !conditions.some((condition) => condition.includes(`config.${document.id}.${key}`)))
      .filter(({ key }) => !sources.some((source) => isNamedIn(source, key)))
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

const listFrontendFiles = (name, files) => files.filter((file) => file.startsWith(`plugins/${name}/frontend/`) && FRONTEND_SOURCE.test(path.posix.basename(file)))

export function verifyTabsAreDeclared() {
  const files = listTrackedFiles()
  const plugins = readPluginManifests(PLUGINS_DIR).map((one) => ({ ...one, frontend: listFrontendFiles(one.name, files).map(readText) }))
  requireMatches('Plugins that register a tab', plugins.filter(hasTabs).length)
  failOnFindings('The tab kinds of a manifest are not the ones the frontend registers', findTabMismatches(plugins))
}

export function verifySettingsAreRead() {
  const files = listTrackedFiles()
  const goFiles = files.filter((file) => file.endsWith('.go') && !file.endsWith('_test.go'))
  const imports = new Map()
  const readImports = (file) => {
    if (!imports.has(file)) imports.set(file, getGoReferences(readText(file)).imports.map((one) => one.value))
    return imports.get(file)
  }
  const plugins = readPluginManifests(PLUGINS_DIR).map((one) => ({
    ...one,
    sources: [...listBackendFiles(`plugins/${one.name}/backend`, goFiles, readImports), ...listFrontendFiles(one.name, files)].map(readText),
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
