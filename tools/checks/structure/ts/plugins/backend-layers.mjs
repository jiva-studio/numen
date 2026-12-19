import { spawnSync } from 'node:child_process'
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

export const SDK_GO_DIR = 'libs/plugin/sdk-go'
export const SHARED_GO_LIBRARIES = `${GO_MODULE_ROOT}libs/shared/`

const OUTER_BACKEND_PACKAGES = ['service', 'engine']
const WIRE_BACKEND_PACKAGE = 'wire'
const NON_INNER_BACKEND_PACKAGES = [
  'cmd',
  ...OUTER_BACKEND_PACKAGES,
  WIRE_BACKEND_PACKAGE,
  'testsupport',
]

const isBackendPackageImport = (value, name) =>
  value.endsWith(`/backend/${name}`) || value.includes(`/backend/${name}/`)

/**
 * The top-level packages of a backend that are layers. Any other top-level package (`domain/...`, or one named after
 * what it computes, such as `epub` or `diff`) is a domain package.
 */
export const BACKEND_LAYER_PACKAGES = [
  'api',
  'cmd',
  'engine',
  'internal',
  'ports',
  'service',
  'testsupport',
  'usecase',
  'wire',
]

/** The folder of the adapters of a backend; the folder below it names the technology of an adapter. */
const ADAPTER_FOLDER = 'internal/adapter/'

/**
 * The standard library packages a use case may import: they compute on values and reach no file, process, network or
 * machine state, and no format, template or reflection package. `crypto/rand`, `runtime`, `os`, `os/exec`, `net`,
 * `syscall`, `path/filepath`, `io/fs`, `log`, `encoding/json`, `html/template`, `reflect` and `image/jpeg` are not on the
 * list: the entropy of an identifier and the processor count reach a use case through a port or an input.
 */
export const USECASE_STANDARD_IMPORTS = [
  'bufio',
  'bytes',
  'cmp',
  'container/list',
  'context',
  'crypto/sha256',
  'encoding/base64',
  'encoding/binary',
  'encoding/hex',
  'errors',
  'fmt',
  'image',
  'io',
  'iter',
  'maps',
  'math',
  'net/url',
  'path',
  'regexp',
  'slices',
  'sort',
  'strconv',
  'strings',
  'sync',
  'sync/atomic',
  'time',
  'unicode',
  'unicode/utf16',
  'unicode/utf8',
]

/**
 * The packages of the Go SDK a use case may import: the note types and the host client, the connection, tool, search
 * source, health, command and contract clients, the cache, the clock port, the performance profile and the error codes.
 * `server`, `hostcall`, `process`, `shared`, `wasm` and `plugintest` belong to the service, the adapters and the tests.
 */
export const USECASE_SDK_PACKAGES = [
  'cache',
  'clock',
  'command',
  'connection',
  'contracts',
  'health',
  'host',
  'performance',
  'rpcerror',
  'searchsource',
  'tools',
]

/**
 * The shared libraries a use case may import by name. `identity` supplies keys and the device chain.
 * A shared library that computes on its arguments (see `findPurePackages`) needs no name here.
 * A use case reaches the Sync server and blob cipher through ports.
 */
export const USECASE_SHARED_PACKAGES = [`${GO_MODULE_ROOT}libs/shared/identity`]

/** Whether `value` is a standard library import: its first element names no host. */
const isStandardImport = (value) => !value.split('/')[0].includes('.')

/** Whether `value` is a module outside this repository. */
const isThirdPartyImport = (value) => !isStandardImport(value) && !value.startsWith(GO_MODULE_ROOT)

/**
 * The packages of `listing` that compute on their arguments: every import of the package is a standard package of
 * `USECASE_STANDARD_IMPORTS` or a package of the listing that computes on its arguments. A vendor engine, an SDK of a
 * service or a driver imports `os`, `net` or a package that does, and is not in the result.
 * `listing` maps each third-party package to its direct imports.
 */
export function findPurePackages(listing) {
  const verdicts = new Map()
  const isPure = (pkg) => {
    if (!verdicts.has(pkg)) {
      verdicts.set(pkg, false)
      verdicts.set(
        pkg,
        listing
          .get(pkg)
          .every((one) =>
            isStandardImport(one)
              ? USECASE_STANDARD_IMPORTS.includes(one)
              : listing.has(one) && isPure(one),
          ),
      )
    }
    return verdicts.get(pkg)
  }
  return new Set([...listing.keys()].filter(isPure))
}

/** The `go list` listing of the third-party packages `packages` need: each one's path mapped to its direct imports. */
function listThirdPartyPackages(plugin, packages) {
  const run = spawnSync(
    'go',
    [
      'list',
      '-deps',
      '-f',
      '{{if not .Standard}}{{.ImportPath}}|{{join .Imports " "}}{{end}}',
      ...packages,
    ],
    { cwd: path.join(REPO_ROOT, 'plugins', plugin), encoding: 'utf8' },
  )
  if (run.status !== 0) throw new Error(`go list in plugins/${plugin} failed: ${run.stderr}`)
  const listing = new Map()
  for (const line of run.stdout.split('\n').filter(Boolean)) {
    const [pkg, imports] = line.split('|')
    listing.set(pkg, imports.split(' ').filter(Boolean))
  }
  return listing
}

/** The third-party packages and the `libs/shared` packages the backends of `files` import that compute on their arguments, read with `go list`. */
function readPureThirdPartyPackages(files) {
  const byPlugin = new Map()
  for (const { file, imports } of files) {
    const [root, plugin, tier] = file.split('/')
    if (root !== 'plugins' || tier !== 'backend') continue
    const wanted = byPlugin.get(plugin) ?? new Set()
    for (const { value } of imports)
      if (isThirdPartyImport(value) || value.startsWith(SHARED_GO_LIBRARIES)) wanted.add(value)
    byPlugin.set(plugin, wanted)
  }
  const pure = new Set()
  for (const [plugin, wanted] of byPlugin) {
    if (wanted.size === 0) continue
    for (const pkg of findPurePackages(listThirdPartyPackages(plugin, [...wanted]))) pure.add(pkg)
  }
  return pure
}

/** The folder of a backend whose files are the domain: the other non-layer top-level packages are named after what they compute. */
const DOMAIN_FOLDER = 'domain'

/** The path of `value` inside the backend of `plugin`, or undefined when `value` is not a package of that backend. */
function getOwnBackendPath(value, plugin) {
  const own = `${GO_MODULE_ROOT}plugins/${plugin}/backend/`
  return value.startsWith(own) ? value.slice(own.length) : undefined
}

/**
 * Whether a backend path names a domain package: `domain/...`, or a top-level package that is not a layer and imports
 * no third-party package that is not pure. `vendors` holds `plugin/package` of each top-level package
 * that does, which is an engine and no domain.
 */
const isDomainPath = (inner, plugin, vendors) => {
  const top = inner.split('/')[0]
  return !BACKEND_LAYER_PACKAGES.includes(top) && !vendors.has(`${plugin}/${top}`)
}

/** The `plugin/package` of each top-level non-layer package of a backend that imports a third-party package that is not pure. */
function findVendorPackages(files, pure) {
  const vendors = new Set()
  for (const { file, imports } of files) {
    const [root, plugin, tier, subpkg] = file.split('/')
    if (root !== 'plugins' || tier !== 'backend' || !subpkg || subpkg.endsWith('.go')) continue
    if (BACKEND_LAYER_PACKAGES.includes(subpkg) || subpkg === DOMAIN_FOLDER) continue
    if (imports.some(({ value }) => isThirdPartyImport(value) && !pure.has(value)))
      vendors.add(`${plugin}/${subpkg}`)
  }
  return vendors
}

const SYNC_PROTOCOL_MODULE = `${GO_MODULE_ROOT}libs/shared/syncprotocol`
const ACCOUNT_PROTOCOL_MODULE = `${GO_MODULE_ROOT}libs/shared/accountprotocol`
/** The client packages of the protocols, which reach a server: they belong in adapters. */
const PROTOCOL_CLIENTS = [
  `${SYNC_PROTOCOL_MODULE}/client`,
  `${SYNC_PROTOCOL_MODULE}/gen/numen/sync/v1/syncv1connect`,
  `${ACCOUNT_PROTOCOL_MODULE}/client`,
  `${ACCOUNT_PROTOCOL_MODULE}/gen/numen/account/v1/accountv1connect`,
]
const isProtocolClient = (value) => PROTOCOL_CLIENTS.includes(value)

/** The technology folder of an adapter path (`internal/adapter/engine/onnx` gives `internal/adapter/engine/`). */
const getAdapterTechnology = (inner) =>
  `${ADAPTER_FOLDER}${inner.slice(ADAPTER_FOLDER.length).split('/')[0]}/`

/** Whether a use case of `plugin` may import `value`: its plugin's `ports` and domain, a listed standard or SDK package, a third-party module. */
function isAllowedUseCaseImport(value, plugin, vendors, pure) {
  if (USECASE_STANDARD_IMPORTS.includes(value)) return true
  if (isThirdPartyImport(value)) return pure.has(value)
  if (value.startsWith(SHARED_GO_LIBRARIES) && pure.has(value)) return true
  const sdk = `${GO_MODULE_ROOT}${SDK_GO_DIR}/`
  if (value.startsWith(sdk))
    return USECASE_SDK_PACKAGES.includes(value.slice(sdk.length).split('/')[0])
  if (USECASE_SHARED_PACKAGES.includes(value)) return true
  const inner = getOwnBackendPath(value, plugin)
  if (inner === undefined) return false
  return inner === 'ports' || inner.startsWith('ports/') || isDomainPath(inner, plugin, vendors)
}

/**
 * Whether an adapter at `adapterPath` of `plugin` may import `value`: anything outside its backend; of its backend the
 * `ports`, the domain, the use case package that declares the interface it satisfies, and the packages of its own
 * technology folder.
 */
function isAllowedAdapterImport(value, plugin, adapterPath, vendors) {
  const inner = getOwnBackendPath(value, plugin)
  if (inner === undefined) return true
  const top = inner.split('/')[0]
  if (top === 'ports' || top === 'usecase' || isDomainPath(inner, plugin, vendors)) return true
  return (inner + '/').startsWith(getAdapterTechnology(adapterPath))
}

/**
 * Finds the imports that run against the layers of a plugin backend. Each layer has an allow list:
 * - a use case (`backend/usecase/...`) imports its plugin's `ports` and domain packages, the standard library packages
 *   of `USECASE_STANDARD_IMPORTS`, the SDK packages of `USECASE_SDK_PACKAGES`, the shared libraries of `USECASE_SHARED_PACKAGES` and the pure third-party packages (read with `go list`); never another use
 *   case, `api`, `wire`, `service`, `engine` or an adapter;
 * - an adapter (`backend/internal/adapter/<technology>/...`) imports, of its own backend, the `ports`, the domain, the
 *   use case package that declares the interface it satisfies and the packages of its own technology folder; never
 *   `api`, `wire`, `service`, `engine` or another technology's adapter.
 * Protocol clients belong in adapters. A domain package imports no client package of the sync or the account protocol.
 * The other packages have a deny list: an inner package (below `service` and `wire`) imports no `service`, `engine` or
 * `wire`; a `wire` package imports no `service`, `engine` or adapter. `wire` is the layer between `service` and `api`,
 * the domain, the use cases and the ports: the service imports it, it imports them, nothing below imports it.
 * `files` holds `{ file, imports }` with each import as `{ line, value }`.
 */
export function findPluginBackendLayerInversions(files, pure = new Set()) {
  const found = []
  const vendors = findVendorPackages(files, pure)
  for (const { file, imports } of files) {
    const [root, plugin, tier, subpkg] = file.split('/')
    if (root !== 'plugins' || tier !== 'backend' || !subpkg || subpkg.endsWith('.go')) continue
    const dir = path.posix.dirname(file.split('/').slice(3).join('/'))
    const refuse = (line, symbol) => found.push({ file, line, symbol })
    if (subpkg === 'usecase') {
      for (const { line, value } of imports) {
        if (!isAllowedUseCaseImport(value, plugin, vendors, pure))
          refuse(
            line,
            `use case ${dir} imports ${value} in plugins/${plugin}; a use case imports its plugin's ports and domain, the standard library that reaches no machine, the SDK's domain types and clients, the pure shared libraries and the pure third-party modules`,
          )
      }
      continue
    }
    if (dir.startsWith(ADAPTER_FOLDER)) {
      for (const { line, value } of imports) {
        if (!isAllowedAdapterImport(value, plugin, dir, vendors))
          refuse(
            line,
            `adapter ${dir} imports ${value} in plugins/${plugin}; an adapter imports the ports, the domain and the use case it implements, and its own technology folder`,
          )
      }
      continue
    }
    const isWire = subpkg === WIRE_BACKEND_PACKAGE
    if (!isWire && NON_INNER_BACKEND_PACKAGES.includes(subpkg)) continue
    const isDomain = isDomainPath(subpkg, plugin, vendors)
    const forbidden = isWire
      ? (value) =>
          OUTER_BACKEND_PACKAGES.some((outer) => isBackendPackageImport(value, outer)) ||
          value.includes(`/backend/${ADAPTER_FOLDER}`)
      : (value) =>
          [...OUTER_BACKEND_PACKAGES, WIRE_BACKEND_PACKAGE].some((outer) =>
            isBackendPackageImport(value, outer),
          )
    for (const { line, value } of imports) {
      if (isDomain && isThirdPartyImport(value) && !pure.has(value))
        refuse(
          line,
          `domain package ${dir} imports ${value} in plugins/${plugin}; a domain package imports third-party packages that import only computing standard packages`,
        )
      else if (isDomain && isProtocolClient(value))
        refuse(
          line,
          `domain package ${dir} imports ${value} in plugins/${plugin}. Protocol clients belong in adapters`,
        )
      else if (forbidden(value))
        refuse(
          line,
          `${isWire ? 'wire' : 'inner'} package backend/${subpkg} imports ${value} in plugins/${plugin}, against the direction service, wire, then api, domain, usecase and ports`,
        )
    }
  }
  return found
}

export function verifyPluginBackendInternalLayers() {
  const files = listShippedFiles(['plugins/*.go']).map((file) => ({
    file,
    imports: getGoReferences(fs.readFileSync(path.join(REPO_ROOT, file), 'utf8')).imports,
  }))
  const countFiles = (folder) =>
    files.filter(({ file }) => file.split('/').slice(2).join('/').startsWith(folder)).length
  requireMatches('plugin use case source files', countFiles('backend/usecase/'))
  requireMatches('plugin adapter source files', countFiles(`backend/${ADAPTER_FOLDER}`))
  failOnFindings(
    'Plugin backend package imports against the layers: a use case or an adapter imports a package off its allow list; a domain package imports a protocol client; an inner package imports service, engine or wire; wire imports service, engine or an adapter',
    findPluginBackendLayerInversions(files, readPureThirdPartyPackages(files)),
  )
}
