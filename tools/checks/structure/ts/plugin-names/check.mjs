import { parse as parseVue } from '@vue/compiler-sfc'
import fs from 'node:fs'
import path from 'node:path'
import { readPluginManifests } from '../../../../shared/manifests.mjs'
import { REPO_ROOT, failOnFindings, listShippedFiles, readSource, requireMatches } from '../../../lib/graph.mjs'

/** The roots that know no particular plugin: the core, the windows and the UI libraries. */
export const PLUGIN_AGNOSTIC_ROOTS = [
  'libs/core/kernel',
  'apps/desktop/editor/src',
  'apps/desktop/flashcards/src',
  'libs/ui/components/src',
  'libs/ui/workbench/src',
]

/**
 * A name a plugin coined: one with a character other than a letter, such as `md.numen.readers.pdf`,
 * `reader:reader-pdf` or `application/pdf`. A name of one plain word (`note`, `files`, `text`) is a word of the
 * product the core and the windows use in their own sense, and is not a name only the plugin gives.
 */
export const isCoinedName = (name) => typeof name === 'string' && /[^A-Za-z]/.test(name)

/**
 * The names each plugin's manifest gives what it contributes: its id, the kinds of its tabs, the ids and content
 * types of its readers, the kinds of the texts it makes and the types of its notes, each with the plugin and what
 * the name is.
 *
 * @param {Array<{ document: object }>} manifests The manifest documents of the plugins, as JSON
 * @returns {Map<string, string>} The coined name and who gave it, such as `md.numen.readers.pdf reader content type`
 */
export function listCoinedNames(manifests) {
  const names = new Map()
  for (const { document: manifest } of manifests) {
    const c = manifest.contributes ?? {}
    const add = (name, what) => {
      if (isCoinedName(name) && !names.has(name)) names.set(name, `${manifest.id} ${what}`)
    }
    add(manifest.id, 'plugin id')
    for (const one of c.tabKinds ?? []) add(one.kind, 'tab kind')
    for (const one of c.readers ?? []) {
      add(one.id, 'reader id')
      for (const type of one.contentTypes ?? []) add(type, 'reader content type')
    }
    for (const one of c.textKinds ?? []) add(one.kind, 'text kind')
    for (const one of c.noteTypes ?? []) add(one.type, 'note type')
  }
  return names
}

/** The quoted strings of a Vue template, attribute values and literals of its expressions, with their lines. */
function readTemplateLiterals(text) {
  const { descriptor } = parseVue(text)
  const template = descriptor.template
  if (!template) return []
  const offset = template.loc.start.line - 1
  const literals = []
  template.content.split('\n').forEach((line, index) => {
    for (const match of line.matchAll(/(["'`])([^"'`\n]*)\1/g)) literals.push({ line: index + 1 + offset, value: match[2] })
  })
  return literals
}

/** A Go package below a folder whose name ends in `test` or `testsupport` is test support, imported only by tests. */
export const isGoTestSupport = (file) => file.endsWith('.go') && path.posix.dirname(file).split('/').some((name) => /test(support)?$/.test(name))

/**
 * The string literals of the files that equal a name a plugin coined.
 *
 * @param {Array<{ file: string, literals: Array<{ line: number, value: string }> }>} sources The literals of each file
 * @param {Map<string, string>} names The coined names and who gave them
 * @returns {Array<{ file: string, line: number, symbol: string }>}
 */
export function findPluginNames(sources, names) {
  const findings = []
  for (const { file, literals } of sources) {
    for (const { line, value } of literals) {
      if (names.has(value)) findings.push({ file, line, symbol: `"${value}" is the ${names.get(value)}` })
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
  const files = listShippedFiles(PLUGIN_AGNOSTIC_ROOTS).filter((file) => /\.(go|ts|vue)$/.test(file) && !/\.d\.ts$/.test(file) && !isGoTestSupport(file))
  requireMatches('Files of the core, the windows and the UI libraries', files.length)
  const sources = files.map(readLiterals).filter(Boolean)
  failOnFindings('The core, a window or a UI library names a plugin, its tab kind, reader, text kind, note type or content type', findPluginNames(sources, names))
}

export const PLUGIN_NAMES_VERIFIERS = [
  {
    id: 'no-plugin-names',
    scope: 'libs',
    module: 'boundary',
    name: 'The Core, the Windows and the UI Libraries Name No Plugin Id, Tab Kind, Reader, Text Kind, Note Type or Content Type a Plugin Contributes',
    run: verifyNoPluginNames,
  },
]
