import fs from 'node:fs'
import path from 'node:path'
import {
  GO_MODULE_ROOT,
  REPO_ROOT,
  failOnFindings,
  getGoReferences,
  listShippedFiles,
  requireMatches,
} from '../../../lib/graph.mjs'
import { SDK_GO_DIR, SHARED_GO_LIBRARIES } from './backend-layers.mjs'

export const MAX_SERVICE_LINES = 600
const REQUIRED_INNER_KINDS = ['domain', 'usecase', 'ports']

/**
 * The service package of a plugin backend is the composition root and the wire. Finds a service
 * whose non-test code is longer than the limit, and says which of the domain, use case and ports
 * packages the backend lacks to move that code into.
 *
 * @param {{ plugin: string, serviceLines: number, innerPackages: string[] }[]} backends
 */
export function findOversizedServices(backends) {
  const found = []
  for (const { plugin, serviceLines, innerPackages } of backends) {
    if (serviceLines <= MAX_SERVICE_LINES) continue
    const missing = REQUIRED_INNER_KINDS.filter(
      (kind) => !innerPackages.some((name) => name === kind || name.startsWith(`${kind}/`)),
    )
    const lacking = missing.length > 0 ? `; the backend has no ${missing.join(', ')} package` : ''
    found.push({
      file: `plugins/${plugin}/backend/service`,
      line: 1,
      symbol: `service holds ${serviceLines} non-test lines, at most ${MAX_SERVICE_LINES}${lacking}`,
    })
  }
  return found
}

/**
 * The standard library packages a service may import: they compute on values and reach no machine, process, file,
 * network or shared state. `net/http` is there for the status codes and the handler type of the SDK server, and
 * `time` for its types; a service that needs the clock takes it from the SDK. `sync`, `os`, `log` and the rest are not
 * on the list.
 */
export const SERVICE_STANDARD_IMPORTS = [
  'bytes',
  'cmp',
  'context',
  'encoding/json',
  'errors',
  'fmt',
  'maps',
  'math',
  'net/http',
  'path',
  'regexp',
  'slices',
  'sort',
  'strconv',
  'strings',
  'time',
  'unicode',
  'unicode/utf8',
]

/** The SDK packages a plugin service may import: every package of the Go SDK. */
const SDK_GO_MODULE = `${GO_MODULE_ROOT}${SDK_GO_DIR}`

/** The packages of the plugin's own backend a service may import: its API, domain, use cases, ports, wire and the assembly that builds the use cases from their dependencies. */
export const SERVICE_OWN_PACKAGES = ['api', 'domain', 'usecase', 'ports', 'wire', 'assembly']

/** The folder of the plugin's own adapters: the service is the composition root and builds them. */
const SERVICE_OWN_ADAPTERS = 'internal/adapter/'

/** Whether a service of `plugin` may import `value`: a listed standard package, an SDK package, a shared library or an own package of the list. */
function isAllowedServiceImport(value, plugin) {
  if (SERVICE_STANDARD_IMPORTS.includes(value)) return true
  if (value === SDK_GO_MODULE || value.startsWith(`${SDK_GO_MODULE}/`)) return true
  if (value.startsWith(SHARED_GO_LIBRARIES)) return true
  const own = `${GO_MODULE_ROOT}plugins/${plugin}/backend/`
  if (!value.startsWith(own)) return false
  const inner = value.slice(own.length)
  return (
    inner.startsWith(SERVICE_OWN_ADAPTERS) || SERVICE_OWN_PACKAGES.includes(inner.split('/')[0])
  )
}

/**
 * Finds the imports of a backend `service` package that are not on the allow list: the listed standard packages, the
 * packages of the Go SDK and of `libs/shared`, the `api`, `domain`, `usecase`, `ports` and `wire` packages of its own plugin and its own
 * `internal/adapter/*` packages. Machine access (`os`, `sync`, `net`), another standard package, a package of another
 * plugin and any other package of its own backend are refused. `files` holds `{ file, imports }` with each import as `{ line, value }`.
 */
export function findServiceImportsOffAllowList(files) {
  const found = []
  for (const { file, imports } of files) {
    const plugin = file.split('/')[1]
    for (const { line, value } of imports) {
      if (!isAllowedServiceImport(value, plugin)) {
        found.push({
          file,
          line,
          symbol: `service imports ${value}, which is not on the allow list; machine access, state and own packages beyond api, domain, usecase, ports, wire and internal/adapter belong behind a use case`,
        })
      }
    }
  }
  return found
}

function listServiceSources() {
  return listShippedFiles(['plugins/*/backend/service/*.go'])
    .filter(
      (file) =>
        /^plugins\/[^/]+\/backend\/service\/[^/]+\.go$/.test(file) && !file.endsWith('_test.go'),
    )
    .map((file) => ({
      file,
      imports: getGoReferences(fs.readFileSync(path.join(REPO_ROOT, file), 'utf8')).imports,
    }))
}

export function verifyPluginServiceImports() {
  const files = listServiceSources()
  requireMatches('plugin service source files', files.length)
  failOnFindings(
    'Plugin backend service package imports a package off the allow list',
    findServiceImportsOffAllowList(files),
  )
}

/** The longest production file of a Go package and the longest package, as the Go source-size check sets them. */
export const MAX_FILE_LINES = 500
export const MAX_PACKAGE_LINES = 3000

/** The lines of a source text, counted as the Go source-size check counts them. */
function countLines(text) {
  return text.split('\n').length - (text.endsWith('\n') || text === '' ? 1 : 0)
}

/**
 * Finds the files and packages of plugin backends that are too long: a production file over `MAX_FILE_LINES`, a package
 * (a directory) over `MAX_PACKAGE_LINES`. Tests are not counted. The `service` package has its own, smaller limit.
 *
 * @param {{ file: string, lines: number }[]} files The production Go files under `plugins/<name>/backend`
 */
export function findOversizedBackendPackages(files) {
  const found = []
  const byDir = new Map()
  for (const { file, lines } of files) {
    if (lines > MAX_FILE_LINES) {
      found.push({
        file,
        line: MAX_FILE_LINES + 1,
        symbol: `file holds ${lines} lines, at most ${MAX_FILE_LINES}`,
      })
    }
    const dir = path.posix.dirname(file)
    byDir.set(dir, (byDir.get(dir) ?? 0) + lines)
  }
  for (const [dir, lines] of byDir) {
    if (lines > MAX_PACKAGE_LINES) {
      found.push({
        file: dir,
        line: 1,
        symbol: `package holds ${lines} non-test lines, at most ${MAX_PACKAGE_LINES}`,
      })
    }
  }
  return found
}

function listBackendFiles() {
  return listShippedFiles(['plugins/*/backend/**/*.go', 'plugins/*/backend/*.go'])
    .filter((file) => /^plugins\/[^/]+\/backend\//.test(file) && !file.endsWith('_test.go'))
    .map((file) => ({
      file,
      lines: countLines(fs.readFileSync(path.join(REPO_ROOT, file), 'utf8')),
    }))
}

function listPluginBackends(files) {
  const byPlugin = new Map()
  for (const { file, lines } of files) {
    const [, plugin, , ...rest] = file.split('/')
    const entry = byPlugin.get(plugin) ?? { plugin, serviceLines: 0, innerPackages: new Set() }
    byPlugin.set(plugin, entry)
    if (rest.length < 2) continue
    if (rest[0] === 'service') {
      entry.hasService = true
      entry.serviceLines += lines
    } else {
      entry.innerPackages.add(rest.slice(0, -1).join('/'))
    }
  }
  return [...byPlugin.values()]
    .filter((entry) => entry.hasService)
    .map((entry) => ({ ...entry, innerPackages: [...entry.innerPackages] }))
}

export function verifyPluginServiceSize() {
  const files = listBackendFiles()
  const backends = listPluginBackends(files)
  requireMatches('plugin backends with a service package', backends.length)
  failOnFindings('Plugin backend package is too large', [
    ...findOversizedServices(backends),
    ...findOversizedBackendPackages(files),
  ])
}
