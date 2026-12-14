#!/usr/bin/env node
/**
 * Writes the version of each plugin, read from git (`version.mjs`), into the plugins a build ships.
 *
 *   node stamp.mjs [--plugins <dir>] [--ref <commit>]
 *
 * Every `<dir>/<folder>/manifest.json` whose folder is a plugin of this repository takes the
 * version of `plugins/<folder>` at `ref`, and `<dir>/plugins-index.json`, when there is one, takes
 * the version of each plugin it lists. The folder defaults to `plugins/` of the repository: a build
 * stamps it in its own checkout before it compiles, packages or indexes anything, and a working copy
 * keeps the unstamped manifests. It needs the full history of the repository.
 */
import { existsSync, readFileSync, readdirSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'
import { readPluginVersion, requireFullHistory } from './version.mjs'

const MANIFEST_FILE = 'manifest.json'
const INDEX_FILE = 'plugins-index.json'

/** The repository root. */
const ROOT = fileURLToPath(new URL('../../', import.meta.url))

const readJson = (file) => JSON.parse(readFileSync(file, 'utf8'))

const writeJson = (file, document) => writeFileSync(file, `${JSON.stringify(document, null, 2)}\n`)

/** The folders under `dir` that hold a manifest.json, by name. */
const listPluginFolders = (dir) =>
  readdirSync(dir, { withFileTypes: true })
    .filter((entry) => entry.isDirectory() && existsSync(join(dir, entry.name, MANIFEST_FILE)))
    .map((entry) => entry.name)
    .sort()

/**
 * The version of every plugin of the repository at `ref`, by plugin id.
 *
 * @param {string} root - the repository root
 * @param {string} ref - the commit the versions are read at
 * @returns {Map<string, { folder: string, version: string }>}
 */
export const readVersionsById = (root, ref = 'HEAD') => {
  requireFullHistory(root)
  const pluginsDir = join(root, 'plugins')
  return new Map(
    listPluginFolders(pluginsDir).map((folder) => [
      readJson(join(pluginsDir, folder, MANIFEST_FILE)).id,
      { folder, version: readPluginVersion(root, folder, ref) },
    ]),
  )
}

/**
 * Writes the versions into the manifests under `dir` and into its index.
 *
 * @param {string} dir - the folder holding the plugins a build ships
 * @param {Map<string, { folder: string, version: string }>} versionsById - from readVersionsById
 * @returns {{ name: string, version: string }[]} each manifest written, by folder name
 * @throws {Error} naming a plugin under `dir`, or in its index, that the repository does not have
 */
export const stampPlugins = (dir, versionsById) => {
  const byFolder = new Map([...versionsById.values()].map((one) => [one.folder, one.version]))
  const stamped = listPluginFolders(dir).map((name) => {
    const version = byFolder.get(name)
    if (version === undefined)
      throw new Error(`${name} under ${dir} is no plugin of the repository`)
    const file = join(dir, name, MANIFEST_FILE)
    writeJson(file, { ...readJson(file), version })
    return { name, version }
  })
  const indexFile = join(dir, INDEX_FILE)
  if (existsSync(indexFile)) {
    const index = readJson(indexFile)
    for (const plugin of index.plugins) {
      const known = versionsById.get(plugin.id)
      if (known === undefined)
        throw new Error(`${plugin.id} in ${indexFile} is no plugin of the repository`)
      plugin.version = known.version
    }
    writeJson(indexFile, index)
  }
  return stamped
}

const readOption = (args, name, fallback) =>
  args.includes(name) ? args[args.indexOf(name) + 1] : fallback

const main = () => {
  const args = process.argv.slice(2)
  const dir = readOption(args, '--plugins', join(ROOT, 'plugins'))
  const ref = readOption(args, '--ref', 'HEAD')
  for (const { name, version } of stampPlugins(dir, readVersionsById(ROOT, ref))) {
    console.log(`${name} ${version}`)
  }
}

if (process.argv[1] === fileURLToPath(import.meta.url)) main()
