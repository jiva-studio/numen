import fs from 'node:fs'
import path from 'node:path'
import ts from 'typescript'
import { readPluginManifests } from '../../../../shared/manifests.mjs'
import { REPO_ROOT, failOnFindings, listShippedFiles, requireMatches } from '../../../lib/graph.mjs'
import { ICON_NAME } from '../plugin-commands/check.mjs'

const SLOTS_FILE = 'libs/shared/protocol/slots.json'
const SHARED_COMMANDS_FILE = 'libs/shared/protocol/commands.json'
const EDITOR_COMMAND_IDS_FILE = 'apps/desktop/notes/ui/src/shared/model/command/ids.ts'
const EDITOR_FEATURES = 'apps/desktop/notes/ui/src/features'
const PLUGIN_DOCUMENT = 'docs/plugins/README.md'
const APP_PREFIX = 'app:'
const TITLE_BAR_COMMANDS = 'titleBar.commands'

const readText = (file) => fs.readFileSync(path.join(REPO_ROOT, file), 'utf8')

const unwrapExpression = (node) =>
  node && (ts.isAsExpression(node) || ts.isSatisfiesExpression(node) || ts.isParenthesizedExpression(node)) ? unwrapExpression(node.expression) : node

const getPropertyName = (property) =>
  property.name && (ts.isIdentifier(property.name) || ts.isStringLiteral(property.name)) ? property.name.text : ''

/** Calls `visit` with every object literal of a TypeScript source and its properties, as pairs of a name and a value. */
function visitObjects(text, visit) {
  const source = ts.createSourceFile('source.ts', text, ts.ScriptTarget.Latest, true)
  const walk = (node) => {
    if (ts.isObjectLiteralExpression(node)) {
      const properties = node.properties.filter(ts.isPropertyAssignment)
      visit(node, new Map(properties.map((one) => [getPropertyName(one), unwrapExpression(one.initializer)])))
    }
    ts.forEachChild(node, walk)
  }
  walk(source)
}

/** The full id of each entry of the `COMMAND` table, by its key: the values are calls of `formatAppCommandId` with a text. */
function readCommandTable(text) {
  const ids = new Map()
  visitObjects(text, (node, properties) => {
    let owner = node.parent
    while (ts.isAsExpression(owner) || ts.isSatisfiesExpression(owner) || ts.isParenthesizedExpression(owner)) owner = owner.parent
    if (!ts.isVariableDeclaration(owner) || owner.name.getText() !== 'COMMAND') return
    for (const [key, call] of properties) {
      if (!ts.isCallExpression(call) || call.expression.getText() !== 'formatAppCommandId') continue
      const id = call.arguments[0]
      if (id && ts.isStringLiteral(id)) ids.set(key, `${APP_PREFIX}${id.text}`)
    }
  })
  return ids
}

/**
 * The commands of the editor by full id, with whether a feature declares each with an icon name.
 *
 * @param {string} idsText The source of the `COMMAND` table
 * @param {string[]} featureTexts The sources that declare the commands, as `{ id: COMMAND.x, iconName: 'y' }`
 * @returns {Map<string, { hasIconName: boolean }>}
 */
export function readEditorCommands(idsText, featureTexts) {
  const keysWithIcon = new Set()
  for (const text of featureTexts) {
    visitObjects(text, (_, properties) => {
      const id = properties.get('id')
      const icon = properties.get('iconName')
      if (!id || !ts.isPropertyAccessExpression(id) || id.expression.getText() !== 'COMMAND') return
      if (icon && ts.isStringLiteral(icon) && ICON_NAME.test(icon.text)) keysWithIcon.add(id.name.text)
    })
  }
  return new Map([...readCommandTable(idsText)].map(([key, id]) => [id, { hasIconName: keysWithIcon.has(key) }]))
}

/**
 * What is wrong with the command of a slot entry, or undefined. A button of the title bar draws the icon of its command.
 *
 * @param {{ slot: string, command: string }} entry
 * @param {Array<{ id: string, icon?: string }>} declared The commands of the manifest the entry is in
 * @param {Map<string, { hasIconName: boolean }>} editorCommands
 * @param {Set<string>} sharedCommands
 */
function getCommandProblem(entry, declared, editorCommands, sharedCommands) {
  const needsIcon = entry.slot === TITLE_BAR_COMMANDS
  if (entry.command.startsWith(APP_PREFIX)) {
    const command = editorCommands.get(entry.command)
    if (!command && !sharedCommands.has(entry.command)) return 'is neither a command of the editor nor a shared command'
    return needsIcon && !command?.hasIconName ? 'has no icon name in the editor' : undefined
  }
  const command = declared.find((one) => one.id === entry.command)
  if (!command) return 'is not declared by the manifest'
  return needsIcon && !ICON_NAME.test(command.icon ?? '') ? 'has no icon name' : undefined
}

/**
 * The slot entries of the manifests that are in no known place or name no known command. A place is a slot of the
 * application, a slot point or a submenu that a plugin declares.
 *
 * @param {Array<{ name: string, document: object }>} manifests The folder and the manifest of each plugin
 * @param {{ slots: string[], sharedCommands: Set<string>, editorCommands: Map<string, { hasIconName: boolean }> }} application
 * @returns {Array<{ file: string, line: number, symbol: string }>}
 */
export function findWrongSlotEntries(manifests, { slots, sharedCommands, editorCommands }) {
  const listContributed = (key) => manifests.flatMap(({ document }) => document.contributes?.[key] ?? [])
  const places = new Set([
    ...slots,
    ...listContributed('slots').map((one) => one.submenu).filter(Boolean),
    ...listContributed('slotPoints').map((one) => one.slot),
  ])
  const findings = []
  for (const { name, document } of manifests) {
    for (const entry of document.contributes?.slots ?? []) {
      const add = (problem) =>
        findings.push({ file: `plugins/${name}/manifest.json`, line: 1, symbol: `${entry.slot} ${entry.command ?? entry.view ?? entry.submenu} ${problem}` })
      if (!places.has(entry.slot)) add('is neither in a slot of the window, nor in a slot point nor in a submenu a plugin declares')
      const problem = entry.command && getCommandProblem(entry, document.contributes.commands ?? [], editorCommands, sharedCommands)
      if (problem) add(problem)
    }
  }
  return findings
}

/** The slots that the section "Slots" of a document does not name. A document without the section names none. */
export function findUndocumentedSlots(text, slots) {
  const start = text.search(/^#{2,3} Slots\s*$/m)
  const rest = start < 0 ? '' : text.slice(start + 1)
  const end = rest.search(/\n## /)
  const section = end < 0 ? rest : rest.slice(0, end)
  return slots
    .filter((slot) => !section.includes(slot))
    .map((slot) => ({ file: PLUGIN_DOCUMENT, line: 1, symbol: `the section "Slots" does not name ${slot}` }))
}

const readSlots = () => JSON.parse(readText(SLOTS_FILE)).slots.map((one) => one.name)

export function verifySlotEntriesNamePlacesAndCommands() {
  const manifests = readPluginManifests(path.join(REPO_ROOT, 'plugins'))
  requireMatches('Slot entries of plugins', manifests.flatMap((one) => one.document.contributes?.slots ?? []).length)
  const features = listShippedFiles([EDITOR_FEATURES]).filter((file) => file.endsWith('.ts'))
  const editorCommands = readEditorCommands(readText(EDITOR_COMMAND_IDS_FILE), features.map(readText))
  requireMatches('Commands of the editor', editorCommands.size)
  const sharedCommands = new Set(JSON.parse(readText(SHARED_COMMANDS_FILE)).commands.map((one) => one.id))
  failOnFindings('A slot entry of a plugin is in no known place or names no known command', findWrongSlotEntries(manifests, { slots: readSlots(), sharedCommands, editorCommands }))
}

export function verifySlotsAreDocumented() {
  const slots = readSlots()
  requireMatches('Slots of the window', slots.length)
  failOnFindings('The plugin documentation leaves out a slot of the window', findUndocumentedSlots(readText(PLUGIN_DOCUMENT), slots))
}

export const PLUGIN_SLOT_VERIFIERS = [
  {
    id: 'slot-entries-name-places-and-commands',
    scope: 'plugins',
    module: 'plugins',
    name: 'Every Slot Entry of a Plugin Manifest Is in a Known Place and Names a Declared, Editor or Shared Command, with an Icon Name in the Title Bar',
    run: verifySlotEntriesNamePlacesAndCommands,
  },
  {
    id: 'slots-documented',
    scope: 'plugins',
    module: 'plugins',
    name: 'The Plugin Documentation Names Every Slot of the Window',
    run: verifySlotsAreDocumented,
  },
]
