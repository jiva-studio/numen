import fs from 'node:fs'
import path from 'node:path'
import { UNSTAMPED_VERSION } from '../../../../plugin-versions/version.mjs'
import { readPluginManifests } from '../../../../shared/manifests.mjs'
import { REPO_ROOT, failOnFindings, listTrackedFiles, requireMatches } from '../../../lib/graph.mjs'

const PLUGINS_DIR = path.join(REPO_ROOT, 'plugins')

/**
 * The plugins whose manifest holds another version than the unstamped one, or whose package.json holds any version.
 *
 * @param {Array<{ name: string, document: object, packageDocument?: object }>} plugins The folder, the manifest and the package.json of each plugin
 * @returns {Array<{ file: string, line: number, symbol: string }>}
 */
export function findStampedVersions(plugins) {
  const findings = []
  for (const { name, document, packageDocument } of plugins) {
    if (document.version !== UNSTAMPED_VERSION) {
      findings.push({ file: `plugins/${name}/manifest.json`, line: 1, symbol: `holds the version ${document.version}, not ${UNSTAMPED_VERSION}` })
    }
    if (packageDocument?.version !== undefined) {
      findings.push({ file: `plugins/${name}/package.json`, line: 1, symbol: `holds the version ${packageDocument.version}` })
    }
  }
  return findings
}

/** The settings of the manifests whose key contains an underscore. */
export function findUnderscoredSettingKeys(plugins) {
  return plugins.flatMap(({ name, document }) =>
    (document.settings ?? [])
      .filter((setting) => setting.key.includes('_'))
      .map((setting) => ({ file: `plugins/${name}/manifest.json`, line: 1, symbol: `the setting key ${setting.key} contains an underscore` })),
  )
}

/** The first word of the folder of a Numen service: the folder is `numen-<name>` and the id `md.numen.<name>`. */
const SERVICE_KIND = 'numen'

const ID_PREFIX = `md.${SERVICE_KIND}.`

const getKebabName = (id) => id.replace(/\./g, '-').replace(/[A-Z]/g, (letter) => `-${letter.toLowerCase()}`)

/** What is wrong with the folder and the id of one plugin. The kind of a plugin is the category its manifest declares. */
function listNamingIssues(folder, { id, contributes }) {
  const issues = []
  const hasPrefix = id.startsWith(ID_PREFIX)
  if (!hasPrefix) issues.push(`the id ${id} does not start with ${ID_PREFIX}`)
  const [kind, ...rest] = folder.split(/[-.]/)
  const wanted = (kind === SERVICE_KIND ? `${SERVICE_KIND}-` : '') + getKebabName(id.slice(ID_PREFIX.length))
  if (!hasPrefix || wanted !== folder.replaceAll('.', '-')) issues.push(`the folder ${folder} differs from the id ${id} without ${ID_PREFIX}`)
  const category = contributes?.category
  if (rest.length === 0 && kind === category) issues.push(`the folder ${folder} is the category of the plugin without a name`)
  if (rest.length > 0 && kind !== SERVICE_KIND && kind !== category) issues.push(`the folder ${folder} does not start with the category ${category} of the plugin`)
  return issues
}

/** The plugins whose folder is not their id in kebab case, or starts with another word than their category. */
export function findMisnamedPlugins(plugins) {
  return plugins.flatMap(({ name, document }) =>
    listNamingIssues(name, document).map((symbol) => ({ file: `plugins/${name}/manifest.json`, line: 1, symbol })),
  )
}

/**
 * The plugins with a backend whose entrypoint is another file than `bin/<folder>`, which the Makefile every plugin shares builds.
 *
 * @param {Array<{ name: string, document: object, hasBackend: boolean }>} plugins
 */
export function findWrongEntrypoints(plugins) {
  return plugins
    .filter(({ name, document, hasBackend }) => hasBackend && document.backend?.entrypoint !== `bin/${name}`)
    .map(({ name, document }) => ({
      file: `plugins/${name}/manifest.json`,
      line: 1,
      symbol: `the backend entrypoint is ${document.backend?.entrypoint}, not bin/${name}`,
    }))
}

/** The plugins without a README.md, which is the text of their About page. */
export function findPluginsWithoutReadme(plugins, files) {
  const present = new Set(files)
  return plugins
    .filter(({ name }) => !present.has(`plugins/${name}/README.md`))
    .map(({ name }) => ({ file: `plugins/${name}`, line: 1, symbol: 'has no README.md' }))
}

function readPackageDocument(name) {
  const file = path.join(PLUGINS_DIR, name, 'package.json')
  return fs.existsSync(file) ? JSON.parse(fs.readFileSync(file, 'utf8')) : undefined
}

export function verifyVersionsAreUnstamped() {
  const plugins = readPluginManifests(PLUGINS_DIR).map((one) => ({ ...one, packageDocument: readPackageDocument(one.name) }))
  requireMatches('Manifests of plugins', plugins.length)
  failOnFindings('A plugin of the tree holds a version of its own, which its build writes', findStampedVersions(plugins))
}

export function verifySettingKeysHoldNoUnderscore() {
  const plugins = readPluginManifests(PLUGINS_DIR)
  requireMatches('Settings of plugins', plugins.flatMap((one) => one.document.settings ?? []).length)
  failOnFindings('A setting key of a plugin contains an underscore', findUnderscoredSettingKeys(plugins))
}

export function verifyPluginNamesFollowTheirKind() {
  const plugins = readPluginManifests(PLUGINS_DIR)
  requireMatches('Manifests of plugins', plugins.length)
  failOnFindings('A plugin is not named after its category and its id', findMisnamedPlugins(plugins))
}

export function verifyEntrypointsAreTheBuiltBinaries() {
  const files = listTrackedFiles()
  const plugins = readPluginManifests(PLUGINS_DIR).map((one) => ({
    ...one,
    hasBackend: files.some((file) => file.startsWith(`plugins/${one.name}/backend/`)),
  }))
  requireMatches('Plugins with a backend', plugins.filter((one) => one.hasBackend).length)
  failOnFindings('A plugin starts another binary than its Makefile builds', findWrongEntrypoints(plugins))
}

export function verifyPluginsHaveReadme() {
  const plugins = readPluginManifests(PLUGINS_DIR)
  requireMatches('Manifests of plugins', plugins.length)
  failOnFindings('A plugin has an empty About page', findPluginsWithoutReadme(plugins, listTrackedFiles()))
}

export const PLUGIN_MANIFEST_VERIFIERS = [
  {
    id: 'plugin-versions-unstamped',
    scope: 'plugins',
    module: 'plugins',
    name: 'A Plugin of the Tree Holds the Unstamped Version in Its Manifest and None in Its package.json',
    run: verifyVersionsAreUnstamped,
  },
  {
    id: 'setting-keys-without-underscore',
    scope: 'plugins',
    module: 'plugins',
    name: 'No Setting Key of a Plugin Manifest Contains an Underscore',
    run: verifySettingKeysHoldNoUnderscore,
  },
  {
    id: 'plugin-names-follow-kind',
    scope: 'plugins',
    module: 'plugins',
    name: 'The Folder of a Plugin Starts with the Category of the Plugin and Is Its Id in Kebab Case',
    run: verifyPluginNamesFollowTheirKind,
  },
  {
    id: 'backend-entrypoint-is-built',
    scope: 'plugins',
    module: 'plugins',
    name: 'The Backend Entrypoint of a Plugin Is the Binary Its Makefile Builds',
    run: verifyEntrypointsAreTheBuiltBinaries,
  },
  {
    id: 'plugins-have-readme',
    scope: 'plugins',
    module: 'plugins',
    name: 'Every Plugin Has a README.md',
    run: verifyPluginsHaveReadme,
  },
]
