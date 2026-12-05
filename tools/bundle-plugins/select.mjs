#!/usr/bin/env node
/**
 * Selection of the plugins an application carries.
 *
 * An application is built for one target (`desktop.editor`, `desktop.flashcards`) and carries every
 * plugin the index lists for that target, whatever the plugin ships: a backend, a frontend, or only
 * contributions such as themes. The build copies the plugins this script prints and then asks it to
 * verify the built application, so the index and the folder cannot disagree.
 *
 *   node select.mjs --target <target> [--plugins <dir>]
 *       prints the folder name of each selected plugin, one per line, ordered by name
 *   node select.mjs --target <target> [--plugins <dir>] --verify <appPluginsDir>
 *       exits with an error naming each selected plugin that has no folder in <appPluginsDir>, and
 *       each README.md or screenshots folder that a plugin holds and its folder there lacks: the
 *       About tab of a plugin draws both, so every build carries them
 */
import { existsSync } from 'node:fs'
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'
import { buildIndex } from '../build-plugin-index/build.mjs'
import { PLUGINS_DIR, readPluginManifests } from '../shared/manifests.mjs'

/**
 * The folder names of the index plugins listed for the target.
 *
 * @param {{ id: string, targets?: string[] }[]} plugins - the plugins of the index
 * @param {Map<string, string>} folderById - the folder name of each plugin id
 * @param {string} target - the application target, as the manifests name it
 * @returns {string[]} the folder names, ordered by name
 * @throws {Error} naming the plugin when a listed plugin has no folder
 */
export const listFolders = (plugins, folderById, target) =>
  plugins
    .filter((plugin) => (plugin.targets ?? []).includes(target))
    .map((plugin) => {
      const folder = folderById.get(plugin.id)
      if (folder === undefined) {
        throw new Error(`plugin ${plugin.id} is in the index and has no folder under the plugins`)
      }
      return folder
    })
    .sort((a, b) => a.localeCompare(b))

/**
 * The folder names of the plugins the index lists for the target.
 *
 * @param {string} target - the application target, as the manifests name it
 * @param {string} pluginsDir - the folder holding the plugins
 * @returns {string[]} the folder names, ordered by name
 */
export const listSelectedPlugins = (target, pluginsDir = PLUGINS_DIR) => {
  const folderById = new Map(
    readPluginManifests(pluginsDir).map(({ name, manifest }) => [manifest.id, name]),
  )
  return listFolders(buildIndex(pluginsDir).plugins, folderById, target)
}

/**
 * The selected plugins that have no folder in the application.
 *
 * @param {string[]} selected - the folder names the application must hold
 * @param {string} appPluginsDir - the plugins folder of the built application
 * @returns {string[]} the missing folder names
 */
export const listMissingPlugins = (selected, appPluginsDir) =>
  selected.filter((name) => !existsSync(join(appPluginsDir, name)))

/** What a plugin folder holds that its About tab draws: the README and the pictures it shows. */
export const PLUGIN_ABOUT_ENTRIES = ['README.md', 'screenshots']

/**
 * The README.md and the screenshots folder that a selected plugin holds and its folder in the
 * application lacks. A plugin with no folder in the application is named by listMissingPlugins.
 *
 * @param {string[]} selected - the folder names the application must hold
 * @param {string} pluginsDir - the folder holding the plugins
 * @param {string} appPluginsDir - the plugins folder of the built application
 * @returns {string[]} the missing entries, as `folder/entry`
 */
export const listMissingAboutEntries = (selected, pluginsDir, appPluginsDir) =>
  selected.flatMap((name) =>
    PLUGIN_ABOUT_ENTRIES.filter(
      (entry) =>
        existsSync(join(pluginsDir, name, entry)) &&
        existsSync(join(appPluginsDir, name)) &&
        !existsSync(join(appPluginsDir, name, entry)),
    ).map((entry) => `${name}/${entry}`),
  )

const readOption = (args, name) => (args.includes(name) ? args[args.indexOf(name) + 1] : undefined)

const main = () => {
  const args = process.argv.slice(2)
  const target = readOption(args, '--target')
  if (target === undefined) {
    console.error(
      'usage: select.mjs --target <target> [--plugins <dir>] [--verify <appPluginsDir>]',
    )
    process.exit(2)
  }
  const pluginsDir = readOption(args, '--plugins') ?? PLUGINS_DIR
  const selected = listSelectedPlugins(target, pluginsDir)
  const appPluginsDir = readOption(args, '--verify')
  if (appPluginsDir === undefined) {
    for (const name of selected) console.log(name)
    return
  }
  const missing = listMissingPlugins(selected, appPluginsDir)
  const lacking = listMissingAboutEntries(selected, pluginsDir, appPluginsDir)
  for (const name of missing)
    console.error(`${name}: listed in the index for ${target}, not in ${appPluginsDir}`)
  for (const entry of lacking)
    console.error(`${entry}: held by the plugin, not in ${appPluginsDir}`)
  if (missing.length > 0 || lacking.length > 0) process.exit(1)
}

if (process.argv[1] === fileURLToPath(import.meta.url)) main()
