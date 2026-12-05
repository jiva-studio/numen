#!/usr/bin/env node
/**
 * Folder sharing of Numen Sync is in a build only with NUMEN_SHARING=1. Before the index is built,
 * this writes the manifest.json of each plugin that has a sharing.json: with the entries of that
 * file where the variable is 1, and without them otherwise. A manifest that already matches is not
 * written.
 *
 *   NUMEN_SHARING=1 node sharing.mjs [--plugins <dir>]
 */
import { readFileSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'
import { isDeepStrictEqual } from 'node:util'
import {
  MANIFEST_FILE,
  PLUGINS_DIR,
  addSharingEntries,
  listPluginNames,
  readSharingEntries,
  removeSharingEntries,
} from '../shared/manifests.mjs'

/** Whether the build has folder sharing. */
export const isSharingBuilt = (env = process.env) => env.NUMEN_SHARING === '1'

/** The manifest document of a plugin with or without its sharing entries. */
export const getBuiltManifest = (document, sharing, isBuilt) => {
  const without = removeSharingEntries(document, sharing)
  return isBuilt ? addSharingEntries(without, sharing) : without
}

/**
 * Writes the manifest of every plugin under `pluginsDir` that has a sharing file, and returns
 * their names.
 */
export const writeSharingEntries = (pluginsDir = PLUGINS_DIR, isBuilt = isSharingBuilt()) =>
  listPluginNames(pluginsDir).filter((name) => {
    const sharing = readSharingEntries(join(pluginsDir, name))
    if (sharing === null) return false
    const file = join(pluginsDir, name, MANIFEST_FILE)
    const document = JSON.parse(readFileSync(file, 'utf8'))
    const built = getBuiltManifest(document, sharing, isBuilt)
    if (!isDeepStrictEqual(built, document)) {
      writeFileSync(file, `${JSON.stringify(built, null, 2)}\n`)
    }
    return true
  })

const main = () => {
  const args = process.argv.slice(2)
  const pluginsDir = args.includes('--plugins') ? args[args.indexOf('--plugins') + 1] : PLUGINS_DIR
  const isBuilt = isSharingBuilt()
  const names = writeSharingEntries(pluginsDir, isBuilt)
  console.log(`folder sharing ${isBuilt ? 'in' : 'out of'} the manifest of ${names.join(', ')}`)
}

if (process.argv[1] === fileURLToPath(import.meta.url)) main()
