import fs from 'node:fs'
import path from 'node:path'
import { readPluginManifests } from '../../../../shared/manifests.mjs'
import { findPluginCommandMismatches } from '../../../../shared/registrations.mjs'
import {
  GO_MODULE_ROOT,
  MODULES_DIR,
  REPO_ROOT,
  failOnFindings,
  getGoModReferences,
  getGoReferences,
  parsePackageJson,
  listShippedFiles,
  readSource,
  requireMatches,
} from '../../../lib/graph.mjs'
import {
  BACKEND_LAYER_PACKAGES,
  USECASE_SDK_PACKAGES,
  USECASE_SHARED_PACKAGES,
  USECASE_STANDARD_IMPORTS,
  findPluginBackendLayerInversions,
  findPurePackages,
  verifyPluginBackendInternalLayers,
} from './backend-layers.mjs'
import {
  MAX_FILE_LINES,
  MAX_PACKAGE_LINES,
  MAX_SERVICE_LINES,
  SERVICE_OWN_PACKAGES,
  SERVICE_STANDARD_IMPORTS,
  findOversizedBackendPackages,
  findOversizedServices,
  findServiceImportsOffAllowList,
  verifyPluginServiceImports,
  verifyPluginServiceSize,
} from './backend-service.mjs'
import {
  compareDirectories,
  findGoLinterSettingsDrift,
  parseEnabledGoLinters,
  verifyPluginConfigGoldenParity,
} from './golden-parity.mjs'
import {
  PLANTED_SLICE_FRONTEND,
  PLANTED_SLICE_REFUSALS,
  findPluginSliceShapeViolations,
  lintPlantedFrontend,
  listPluginSlices,
  readBoundaryLines,
  verifyPluginFrontendSlices,
} from './frontend-slices.mjs'

export {
  BACKEND_LAYER_PACKAGES,
  MAX_FILE_LINES,
  MAX_PACKAGE_LINES,
  MAX_SERVICE_LINES,
  PLANTED_SLICE_FRONTEND,
  PLANTED_SLICE_REFUSALS,
  SERVICE_OWN_PACKAGES,
  SERVICE_STANDARD_IMPORTS,
  USECASE_SDK_PACKAGES,
  USECASE_SHARED_PACKAGES,
  USECASE_STANDARD_IMPORTS,
  compareDirectories,
  findGoLinterSettingsDrift,
  findOversizedBackendPackages,
  findOversizedServices,
  findPluginBackendLayerInversions,
  findPluginSliceShapeViolations,
  findPurePackages,
  findServiceImportsOffAllowList,
  lintPlantedFrontend,
  listPluginSlices,
  parseEnabledGoLinters,
  readBoundaryLines,
  verifyPluginBackendInternalLayers,
  verifyPluginConfigGoldenParity,
  verifyPluginFrontendSlices,
  verifyPluginServiceImports,
  verifyPluginServiceSize,
}

const CORE_MODULE = `${GO_MODULE_ROOT}libs/core/kernel`

/** The file of the protocol library that declares the version of the plugin protocol. */
const PROTOCOL_VERSION_FILE = path.join(REPO_ROOT, 'libs', 'shared', 'protocol', 'version.go')

/** The plugin protocol version the Go source `text` declares as `PluginProtocolVersion`. */
export function readPluginProtocolVersion(text) {
  const match = /^const PluginProtocolVersion = (\d+)$/m.exec(text)
  if (match === null) throw new Error('PluginProtocolVersion is not declared as a number')
  return Number(match[1])
}

/** The plugins whose manifest names a protocol other than `expected`. */
export function findProtocolMismatches(manifests, expected) {
  return manifests
    .filter((one) => one.manifest.protocol !== expected)
    .map((one) => `${one.name}: protocol ${one.manifest.protocol}, want ${expected}`)
}

export function verifyPluginsStatic() {
  const pluginsDir = path.join(MODULES_DIR, 'plugins')
  const manifests = readPluginManifests(pluginsDir)
  const mismatches = findProtocolMismatches(
    manifests,
    readPluginProtocolVersion(fs.readFileSync(PROTOCOL_VERSION_FILE, 'utf8')),
  )
  if (mismatches.length > 0) {
    throw new Error(
      'Plugin manifest names another plugin protocol version:\n' + mismatches.join('\n'),
    )
  }

  const commandMismatches = findPluginCommandMismatches(pluginsDir)
  if (commandMismatches.length > 0) {
    throw new Error(
      'Plugin command declaration and handler mismatch:\n' + commandMismatches.join('\n'),
    )
  }

  if (fs.existsSync(path.join(pluginsDir, 'shared'))) {
    throw new Error('plugins/shared exists: a plugin shares code only through the SDK')
  }

  const leaks = []
  for (const file of listShippedFiles(['plugins'])) {
    if (!file.endsWith('.go') && path.basename(file) !== 'go.mod') continue
    const text = fs.readFileSync(path.join(REPO_ROOT, file), 'utf8')
    const { imports } = file.endsWith('.go') ? getGoReferences(text) : getGoModReferences(text)
    for (const { line, value } of imports) {
      if (value === CORE_MODULE || value.startsWith(`${CORE_MODULE}/`)) {
        leaks.push({ file, line, symbol: value })
      }
    }
  }
  failOnFindings('Plugin imports core package', leaks)
}

/** The packages a plugin depends on; their `package.json` `exports` declare the entries a plugin may name. */
const SDK_PACKAGE = '@numen/plugin-sdk'
const PLUGIN_PACKAGES = [SDK_PACKAGE, '@numen/ui']

/** A build configuration file, which may name the build entries a package declares. */
const BUILD_CONFIGURATION = /\.config\.[cm]?[jt]s$/

/** The test entries a package declares; a plugin file may name them. */
const TEST_ENTRIES = ['./testing', './contracts/testing']

/**
 * The entry of the contracts between plugins. The main entry of the SDK may not re-export them (the
 * contracts-imports check keeps every library without them), so a plugin names this entry.
 */
const CONTRACTS_ENTRY = './contracts'

/**
 * Lists the specifiers of `files` that reach into a plugin package beyond its main entry. `files`
 * holds `{ file, literals }` with each literal as `{ line, value }`, and `exportsByPackage` maps a
 * package name to the keys and targets of its `exports`. A deep path passes when the package
 * declares it and it is the test entry, the contracts entry, a stylesheet, or named from a build
 * configuration file.
 */
export function findPluginEntryViolations(files, exportsByPackage) {
  const found = []
  for (const { file, literals } of files) {
    for (const { line, value } of literals) {
      const name = PLUGIN_PACKAGES.find((one) => value.startsWith(one + '/'))
      if (!name) continue
      const entry = '.' + value.slice(name.length)
      const target = exportsByPackage[name]?.[entry]
      if (target === undefined) {
        found.push({
          file,
          line,
          symbol: `${JSON.stringify(value)} is not an entry ${name} declares`,
        })
        continue
      }
      const targetPath = typeof target === 'string' ? target : JSON.stringify(target)
      const isAllowed =
        TEST_ENTRIES.includes(entry) ||
        (entry === CONTRACTS_ENTRY && name === SDK_PACKAGE) ||
        /\.css\b/.test(targetPath) ||
        BUILD_CONFIGURATION.test(path.basename(file))
      if (!isAllowed)
        found.push({
          file,
          line,
          symbol: `${JSON.stringify(value)} reaches past the main entry of ${name}`,
        })
    }
  }
  return found
}

/** The `exports` map of each plugin package, read from the `package.json` under `libs/` that names it. */
export function readPluginPackageExports() {
  const result = {}
  for (const file of listShippedFiles(['libs']).filter(
    (one) => path.basename(one) === 'package.json' && !one.includes('node_modules/'),
  )) {
    const manifest = parsePackageJson(fs.readFileSync(path.join(REPO_ROOT, file), 'utf8'))
    if (PLUGIN_PACKAGES.includes(manifest.name)) result[manifest.name] = manifest.exports ?? {}
  }
  return result
}

/** A plugin imports `@numen/plugin-sdk` and `@numen/ui` through their main entry, and from the test entry, the contracts entry, stylesheets and build entries a package declares. */
export function verifyPluginsUseMainEntry() {
  const exportsByPackage = readPluginPackageExports()
  for (const name of PLUGIN_PACKAGES)
    requireMatches(`exports of ${name}`, Object.keys(exportsByPackage[name] ?? {}).length)
  const files = []
  let named = 0
  for (const file of listShippedFiles(['plugins'])) {
    if (!/\.(ts|tsx|mts|cts|js|mjs|cjs|vue)$/.test(file)) continue
    const source = readSource(file)
    if (!source) continue
    const literals = source.literals.filter(({ value }) =>
      PLUGIN_PACKAGES.some((one) => value === one || value.startsWith(one + '/')),
    )
    named += literals.length
    files.push({ file, literals })
  }
  requireMatches('plugin references to the plugin packages', named)
  failOnFindings(
    'A plugin reaches past the main entry of @numen/plugin-sdk or @numen/ui',
    findPluginEntryViolations(files, exportsByPackage),
  )
}

export const PLUGIN_VERIFIERS = [
  {
    id: 'plugin-config-golden-parity',
    scope: 'plugins',
    module: 'plugins',
    name: 'Plugin Configs Match Golden Example plugins/.example/ & Root .golangci.yml',
    run: verifyPluginConfigGoldenParity,
  },
  {
    id: 'plugin-backend-layers',
    scope: 'plugins',
    module: 'plugins',
    name: 'Plugin Backend Internal Hexagonal Layer Direction',
    run: verifyPluginBackendInternalLayers,
  },
  {
    id: 'plugin-service-size',
    scope: 'plugins',
    module: 'plugins',
    name: 'Plugin Backend Packages Stay Within The File, Package And Service Size Limits',
    run: verifyPluginServiceSize,
  },
  {
    id: 'plugin-service-imports',
    scope: 'plugins',
    module: 'plugins',
    name: 'Plugin Backend Service Package Imports Only The Allow List',
    run: verifyPluginServiceImports,
  },
  {
    id: 'plugins-leakage',
    scope: 'plugins',
    module: 'plugins',
    name: 'Plugin Static Non-Leakage & Manifest Schema Validation',
    run: verifyPluginsStatic,
  },
  {
    id: 'plugins-use-main-entry',
    scope: 'plugins',
    module: 'plugins',
    name: 'Plugins Import the SDK and UI Through Their Main Entry (only the test entry, the contracts entry, stylesheets and build entries a package declares in exports)',
    run: verifyPluginsUseMainEntry,
  },
  {
    id: 'plugin-frontend-slices',
    isLint: true,
    scope: 'plugins',
    module: 'plugins',
    name: 'Plugin Frontend Slices (a slice is its index and four segments; no sibling slice, no deep import; the rule is proven on a planted frontend)',
    run: verifyPluginFrontendSlices,
  },
]
