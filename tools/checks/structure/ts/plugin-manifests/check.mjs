import fs from 'node:fs'
import path from 'node:path'
import { UNSTAMPED_VERSION } from '../../../../plugin-versions/version.mjs'
import { readPluginManifests } from '../../../../shared/manifests.mjs'
import { REPO_ROOT, failOnFindings, requireMatches } from '../../../lib/graph.mjs'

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
]
