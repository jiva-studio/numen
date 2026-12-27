import fs from 'node:fs'
import path from 'node:path'
import { readPluginManifests } from '../../../../shared/manifests.mjs'
import { UNREADABLE_FIELD, findPluginCommandMismatches, listRegistrations } from '../../../../shared/registrations.mjs'
import { REPO_ROOT, failOnFindings, requireMatches } from '../../../lib/graph.mjs'

const PLUGINS_DIR = path.join(REPO_ROOT, 'plugins')

/** The name of an icon, such as `file-plus`. */
export const ICON_NAME = /^[a-z][a-z0-9]*(-[a-z0-9]+)*$/

/**
 * The commands a manifest declares at its top level, and those under `contributes.commands` without a title or an icon name.
 *
 * @param {Array<{ name: string, document: object }>} manifests The folder and the manifest of each plugin
 * @returns {Array<{ file: string, line: number, symbol: string }>}
 */
export function findIncompleteCommands(manifests) {
  const findings = []
  for (const { name, document } of manifests) {
    const add = (symbol) => findings.push({ file: `plugins/${name}/manifest.json`, line: 1, symbol })
    if (document.commands !== undefined) add('declares commands at the top level')
    for (const command of document.contributes?.commands ?? []) {
      if (!command.title) add(`${command.id} has no title`)
      if (!ICON_NAME.test(command.icon ?? '')) add(`${command.id} has no icon name`)
    }
  }
  return findings
}

/**
 * The `register.addCommand` calls whose options cannot be read, or are not an id, a handler and, where the command has
 * items, `listItems`.
 *
 * @param {Array<{ file: string, fields: string[] }>} registrations The calls, with the names of the options each passes
 * @returns {Array<{ file: string, line: number, symbol: string }>}
 */
export function findWrongRegistrations(registrations) {
  const findings = []
  for (const { file, fields } of registrations) {
    if (fields.includes(UNREADABLE_FIELD)) {
      findings.push({ file, line: 1, symbol: 'registers a command with options the check cannot read' })
      continue
    }
    const allowed = fields.includes('listItems') ? 'handler,id,listItems' : 'handler,id'
    if ([...fields].sort().join() !== allowed) findings.push({ file, line: 1, symbol: `registers a command with ${fields.join(', ')}` })
  }
  return findings
}

/** The commands and shared handlers under `pluginsDir` that a manifest declares and no code handles, or the reverse. */
export function findUnmatchedCommands(pluginsDir) {
  return findPluginCommandMismatches(pluginsDir).map((text) => {
    const end = text.indexOf(': ')
    return { file: `plugins/${text.slice(0, end)}/manifest.json`, line: 1, symbol: text.slice(end + 2) }
  })
}

function listFrontendRegistrations() {
  return readPluginManifests(PLUGINS_DIR)
    .map(({ name }) => path.join(PLUGINS_DIR, name, 'frontend'))
    .filter((dir) => fs.existsSync(dir))
    .flatMap(listRegistrations)
    .map((one) => ({ ...one, file: path.relative(REPO_ROOT, one.file) }))
}

export function verifyCommandsAreComplete() {
  const manifests = readPluginManifests(PLUGINS_DIR)
  requireMatches('Commands of plugins', manifests.flatMap((one) => one.document.contributes?.commands ?? []).length)
  failOnFindings('A manifest declares a command outside contributes.commands, or one without a title or an icon name', findIncompleteCommands(manifests))
}

export function verifyRegistrationsHoldOnlyHandlers() {
  const registrations = listFrontendRegistrations()
  requireMatches('Commands registered by plugin frontends', registrations.length)
  failOnFindings('A plugin frontend registers a command with other options than an id, a handler and its items', findWrongRegistrations(registrations))
}

export function verifyCommandsHaveHandlers() {
  requireMatches('Manifests of plugins', readPluginManifests(PLUGINS_DIR).length)
  failOnFindings('A declared command or handler has no handler in the code, or a registered one is not declared', findUnmatchedCommands(PLUGINS_DIR))
}

export const PLUGIN_COMMAND_VERIFIERS = [
  {
    id: 'plugin-commands-complete',
    scope: 'plugins',
    module: 'plugins',
    name: 'A Plugin Manifest Declares Its Commands under contributes.commands, Each with a Title and an Icon Name',
    run: verifyCommandsAreComplete,
  },
  {
    id: 'plugin-registrations-hold-handlers',
    scope: 'plugins',
    module: 'plugins',
    name: 'A Plugin Frontend Registers a Command with an Id, a Handler and Its Items or None',
    run: verifyRegistrationsHoldOnlyHandlers,
  },
  {
    id: 'plugin-commands-have-handlers',
    scope: 'plugins',
    module: 'plugins',
    name: 'Every Declared Command and Handler of a Plugin Has a Handler in Its Code, and Every Handler Is Declared',
    run: verifyCommandsHaveHandlers,
  },
]
