import { parse as parseVue } from '@vue/compiler-sfc'
import fs from 'node:fs'
import path from 'node:path'
import ts from 'typescript'
import { readPluginManifests } from '../../../../shared/manifests.mjs'
import { CONTRACT_DIRS } from '../contracts-imports/check.mjs'
import { CHECKS_DIR, REPO_ROOT, failOnFindings, listShippedFiles, readSource, requireMatches } from '../../../lib/graph.mjs'

/**
 * The code that knows no particular plugin, the core, the windows and the UI libraries, as git pathspecs: the paths of
 * this rule in tools/checks/rules.json but the manifests it reads the names from.
 */
function getReadPathspecs() {
  const { checks } = JSON.parse(fs.readFileSync(path.join(CHECKS_DIR, 'rules.json'), 'utf8'))
  const rule = checks.find((one) => one.name === 'ts/plugin-names')
  return rule.paths
    .filter((one) => {
      const base = path.posix.basename(one)
      return base !== 'manifest.json' && base !== 'slots.json'
    })
    .map((one) => `:(glob)${one}`)
}

/**
 * A name a plugin coined: one with a character other than a letter, such as `md.numen.readers.pdf`,
 * `reader:reader-pdf` or `application/pdf`. A name of one plain word (`note`, `files`, `text`) is a word of the
 * product the core and the windows use in their own sense, and is not a name only the plugin gives.
 */
export const isCoinedName = (name) => typeof name === 'string' && /[^A-Za-z]/.test(name)

/** What listCoinedNames calls the id of a plugin. */
const PLUGIN_ID = 'plugin id'

/** The slots owned by the application itself, declared in `libs/shared/protocol/slots.json`. */
function readApplicationSlots() {
  const { slots } = JSON.parse(fs.readFileSync(path.join(REPO_ROOT, 'libs/shared/protocol/slots.json'), 'utf8'))
  return new Set(slots.map((one) => one.name))
}

/**
 * The names each plugin's manifest gives what it contributes: its id, tab kinds, readers and their content types,
 * text kinds, note types, commands, connection types, themes, plugin-owned slot points, listeners, editor extensions,
 * search functions and plugin-scoped view capabilities.
 *
 * @param {Array<{ document: object }>} manifests The manifest documents of the plugins, as JSON
 * @param {Set<string>} applicationSlots The slot names owned by the application itself
 * @returns {Map<string, string>} The coined name and who gave it, such as `md.numen.readers.pdf reader content type`
 */
export function listCoinedNames(manifests, applicationSlots = readApplicationSlots()) {
  const names = new Map()
  for (const { document: manifest } of manifests) {
    const c = manifest.contributes ?? {}
    const add = (name, what) => {
      if (isCoinedName(name) && !names.has(name)) names.set(name, `${manifest.id} ${what}`)
    }
    add(manifest.id, PLUGIN_ID)
    for (const one of c.tabKinds ?? []) add(one.kind, 'tab kind')
    for (const one of c.readers ?? []) {
      add(one.id, 'reader id')
      for (const type of one.contentTypes ?? []) add(type, 'reader content type')
    }
    for (const one of c.textKinds ?? []) add(one.kind, 'text kind')
    for (const one of c.noteTypes ?? []) add(one.type, 'note type')
    for (const one of c.commands ?? []) add(one.id, 'command id')
    for (const one of c.connectionTypes ?? []) add(one.id, 'connection type')
    for (const one of c.themes ?? []) add(one.id, 'theme id')
    for (const one of c.slotPoints ?? []) {
      if (!applicationSlots.has(one.slot)) add(one.slot, 'slot point')
    }
    for (const one of c.listeners ?? []) add(one.name, 'listener')
    for (const one of c.editor?.extensions ?? []) add(one.id, 'editor extension')
    for (const one of c.searchFunctions?.functions ?? []) add(one.name, 'search function')
    for (const capability of c.viewCapabilities ?? []) {
      if (typeof capability === 'string' && capability.startsWith(`${manifest.id}.`)) {
        add(capability, 'view capability')
      }
    }
  }
  return names
}

/** The string literals of a template expression, from its TypeScript syntax tree, on the lines of the template. */
function readExpressionLiterals(expression, line) {
  const source = ts.createSourceFile('expression.ts', `(${expression})`, ts.ScriptTarget.Latest, true)
  const literals = []
  const visit = (node) => {
    const at = () => line + source.getLineAndCharacterOfPosition(node.getStart(source)).line
    if (ts.isStringLiteral(node) || ts.isNoSubstitutionTemplateLiteral(node)) literals.push({ line: at(), value: node.text })
    else if (ts.isTemplateExpression(node)) literals.push({ line: at(), value: node.head.text })
    ts.forEachChild(node, visit)
  }
  visit(source)
  return literals
}

/** The template node types of @vue/compiler-core that hold text: an element, an interpolation, an attribute, a directive. */
const ELEMENT = 1
const INTERPOLATION = 5
const ATTRIBUTE = 6
const DIRECTIVE = 7

/** The strings of a Vue template, from its syntax tree: the values of its attributes and the literals of its expressions. */
export function readTemplateLiterals(text) {
  const { descriptor } = parseVue(text)
  const literals = []
  const visit = (node) => {
    if (node.type === INTERPOLATION) literals.push(...readExpressionLiterals(node.content.content, node.content.loc.start.line))
    if (node.type === ELEMENT) {
      for (const prop of node.props) {
        if (prop.type === ATTRIBUTE && prop.value) literals.push({ line: prop.value.loc.start.line, value: prop.value.content })
        if (prop.type === DIRECTIVE && prop.exp) literals.push(...readExpressionLiterals(prop.exp.content, prop.exp.loc.start.line))
      }
    }
    for (const child of node.children ?? []) visit(child)
  }
  if (descriptor.template?.ast) visit(descriptor.template.ast)
  return literals
}

/** A Go package below a folder whose name ends in `test` or `testsupport` is test support, imported only by tests. */
export const isGoTestSupport = (file) => file.endsWith('.go') && path.posix.dirname(file).split('/').some((name) => /test(support)?$/.test(name))

/** A file of a contract package of an SDK: one below `contracts/<name>/`, the only place that publishes a plugin id. */
const isContractFile = (file) => Object.values(CONTRACT_DIRS).some((dir) => file.startsWith(`${dir}/`) && file.slice(dir.length + 1).includes('/'))

const isPluginId = (value, names) => names.get(value) === `${value} ${PLUGIN_ID}`

/**
 * The string literals of the files that equal a name a plugin coined. A contract package may hold the id of a plugin,
 * under which other plugins reach the plugin of the contract, and no other coined name.
 *
 * @param {Array<{ file: string, literals: Array<{ line: number, value: string }> }>} sources The literals of each file
 * @param {Map<string, string>} names The coined names and who gave them
 * @returns {Array<{ file: string, line: number, symbol: string }>}
 */
export function findPluginNames(sources, names) {
  const findings = []
  for (const { file, literals } of sources) {
    for (const { line, value } of literals) {
      if (names.has(value) && !(isContractFile(file) && isPluginId(value, names))) findings.push({ file, line, symbol: `"${value}" is the ${names.get(value)}` })
    }
  }
  return findings
}

/** The literals of a shipped file of the roots: the script and template literals of a component, the string literals of the rest. */
export function readLiterals(file) {
  const source = readSource(file)
  if (!source) return null
  const literals = [...source.literals]
  if (file.endsWith('.vue')) literals.push(...readTemplateLiterals(fs.readFileSync(path.join(REPO_ROOT, file), 'utf8')))
  return { file, literals }
}

export function verifyNoPluginNames() {
  const names = listCoinedNames(readPluginManifests())
  requireMatches('Names coined by the plugins', names.size)
  const files = listShippedFiles(getReadPathspecs()).filter((file) => /\.(go|ts|vue)$/.test(file) && !/\.d\.ts$/.test(file) && !isGoTestSupport(file))
  requireMatches('Files of the core, the windows and the UI libraries', files.length)
  const sources = files.map(readLiterals).filter(Boolean)
  failOnFindings('The core, a window or a UI library names a plugin outside a contract package of an SDK, or its tab kind, reader, text kind, note type or content type', findPluginNames(sources, names))
}

export const PLUGIN_NAMES_VERIFIERS = [
  {
    id: 'no-plugin-names',
    scope: 'libs',
    module: 'boundary',
    name: 'The Core, the Windows and the UI Libraries Name No Plugin Id, Tab Kind, Reader, Text Kind, Note Type or Content Type a Plugin Contributes (a contract package, libs/plugin/sdk-go/contracts/<name> or libs/plugin/sdk-ts/src/contracts/<name>, may hold a plugin id and no other of these names)',
    run: verifyNoPluginNames,
  },
]
