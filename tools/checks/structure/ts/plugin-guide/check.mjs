import fs from 'node:fs'
import path from 'node:path'
import { REPO_ROOT, failOnFindings, requireMatches } from '../../../lib/graph.mjs'

const GUIDE_FILE = 'docs/plugins/README.md'
const VOCABULARY_FILE = 'libs/shared/protocol/vocabulary.json'
const MANIFEST_READER_FILE = 'libs/plugin/catalog/manifest/manifest.go'

const readText = (file) => fs.readFileSync(path.join(REPO_ROOT, file), 'utf8')

const listQuotedNames = (text) => [...text.matchAll(/`([^`]+)`/g)].map(([, name]) => name)

/** The names in backticks on the line of the guide that describes a field of the manifest, up to the text `end`. */
export function readFieldNames(guide, field, end) {
  const start = `- **\`${field}\`**`
  const line = guide.split('\n').find((one) => one.startsWith(start))
  if (line === undefined) return []
  const text = line.slice(start.length)
  return listQuotedNames(end !== undefined && text.includes(end) ? text.slice(0, text.indexOf(end)) : text)
}

/** The first name in backticks of each point of the list below the line of the guide that describes a field. */
export function readFieldPoints(guide, field) {
  const lines = guide.split('\n')
  const start = lines.findIndex((one) => one.startsWith(`- **\`${field}\`**`))
  if (start < 0) return []
  const names = []
  for (const line of lines.slice(start + 1)) {
    if (/^(- \*\*`|---|## )/.test(line)) break
    if (line.startsWith('  - `')) names.push(listQuotedNames(line)[0])
  }
  return names
}

/** The value of the text constant `name` of a Go source. */
export function readGoConstant(source, name) {
  const value = new RegExp(`^(?:const |\\t)${name}\\s*=\\s*"([^"]*)"$`, 'm').exec(source)?.[1]
  if (value === undefined) throw new Error(`${MANIFEST_READER_FILE} declares no text constant ${name}`)
  return value
}

/** The texts the Go function `name` returns, which returns one literal list of texts and text constants. */
export function readGoList(source, name) {
  const body = new RegExp(`^func ${name}\\(\\) \\[\\]string \\{\\n\\treturn \\[\\]string\\{([^}]*)\\}\\n\\}$`, 'm').exec(source)?.[1]
  if (body === undefined) throw new Error(`${MANIFEST_READER_FILE} declares no function ${name} that returns a literal list`)
  return body
    .split(',')
    .map((item) => item.trim())
    .filter(Boolean)
    .map((item) => (item.startsWith('"') ? item.slice(1, -1) : readGoConstant(source, item)))
}

/** The names the guide lists and the manifest reader refuses, and the names the reader accepts and the guide leaves out. */
export function findGuideDifferences(field, documented, accepted) {
  const add = (symbol) => ({ file: GUIDE_FILE, line: 1, symbol })
  return [
    ...documented.filter((name) => !accepted.includes(name)).map((name) => add(`${field} lists ${name}, which the manifest reader refuses`)),
    ...accepted.filter((name) => !documented.includes(name)).map((name) => add(`${field} leaves out ${name}`)),
  ]
}

export function verifyGuideListsWhatManifestsDeclare() {
  const guide = readText(GUIDE_FILE)
  const reader = readText(MANIFEST_READER_FILE)
  const permissions = JSON.parse(readText(VOCABULARY_FILE)).permissions.map((one) => one.name)
  const fields = [
    ['permissions', readFieldNames(guide, 'permissions', 'Any other value'), [...permissions, `${readGoConstant(reader, 'PermissionConnectionsUse')}<operation>`]],
    ['capabilities', readFieldNames(guide, 'capabilities'), readGoList(reader, 'ListPluginCapabilities')],
    ['activationEvents', readFieldPoints(guide, 'activationEvents'), readGoList(reader, 'ListPluginActivationEvents')],
  ]
  for (const [field, documented, accepted] of fields) {
    requireMatches(`Names of ${field} in the guide`, documented.length)
    requireMatches(`Names of ${field} the manifest reader accepts`, accepted.length)
  }
  failOnFindings('The plugin guide and the manifest reader list other names', fields.flatMap((one) => findGuideDifferences(...one)))
}

export const PLUGIN_GUIDE_VERIFIERS = [
  {
    id: 'guide-lists-manifest-names',
    scope: 'plugins',
    module: 'plugins',
    name: 'The Plugin Guide Lists the Permissions, the Capabilities and the Activation Events a Manifest May Declare',
    run: verifyGuideListsWhatManifestsDeclare,
  },
]
