import { runTool } from '../../../../shared/tools.mjs'
import fs from 'node:fs'
import path from 'node:path'
import { createRequire } from 'node:module'
import {
  GO_MODULE_ROOT,
  REPO_ROOT,
  failOnFindings,
  getGoModReferences,
  getGoReferences,
  parseGoWork,
  requireMatches,
} from '../../../lib/graph.mjs'
import {
  CONTENT_MD5_CAP,
  CONTENT_MD5_REASON,
  STRYKER_DISABLE_CAP,
  findFileListsInCheckData,
  findFileListsInChecks,
  findStrykerDisables,
  findStrykerFindings,
  findStylelintSuppressions,
  findSuppressions,
  isGenerated,
  readTrackedSources,
  verifyNoSuppressions,
} from './suppressions.mjs'

export {
  CONTENT_MD5_CAP,
  CONTENT_MD5_REASON,
  STRYKER_DISABLE_CAP,
  findFileListsInCheckData,
  findFileListsInChecks,
  findStrykerDisables,
  findStrykerFindings,
  findStylelintSuppressions,
  findSuppressions,
  isGenerated,
  verifyNoSuppressions,
}

const require = createRequire(import.meta.url)

/* ---------------------------- Plugin isolation ---------------------------- */

/** The plugin directory a path belongs to: the capture of `plugins/(*)/`. */
export function getPluginCapture(file) {
  return /^plugins\/([^/]+)\//.exec(file)?.[1]
}

const GO_PLUGIN_PREFIX = `${GO_MODULE_ROOT}plugins/`

/**
 * Every reference from a file of plugin X to a plugin Y other than X: a Go import, and a dependency on the
 * package of Y; the imports of scripts are checked by `dependency-graph`. `sources` are `{ file, text }`
 * below `plugins/`; `packageNames` maps a plugin directory to its npm package name.
 */
export function findPluginCrossings(sources, packageNames) {
  const plugins = new Set(sources.map(({ file }) => getPluginCapture(file)).filter(Boolean))
  const found = []
  for (const { file, text } of sources) {
    const own = getPluginCapture(file)
    if (!own) continue
    const report = (other, how, line) => {
      if (other && other !== own && plugins.has(other)) {
        found.push({ file, line, symbol: `${how} ${other}` })
      }
    }
    if (file.endsWith('.go') || file.endsWith('/go.mod')) {
      const refs = file.endsWith('.go') ? getGoReferences(text) : getGoModReferences(text)
      for (const { line, value } of refs.imports) {
        if (value.startsWith(GO_PLUGIN_PREFIX)) {
          const other = value.slice(GO_PLUGIN_PREFIX.length).split('/')[0]
          report(other, 'Go import of', line)
        }
      }
      continue
    }
    if (path.basename(file) === 'package.json') {
      const manifest = JSON.parse(text)
      for (const field of [
        'dependencies',
        'devDependencies',
        'peerDependencies',
        'optionalDependencies',
      ]) {
        for (const name of Object.keys(manifest[field] ?? {})) {
          const other = [...packageNames].find(([, one]) => one === name)?.[0]
          report(other, `${field} names`, 1)
        }
      }
    }
  }
  return found
}

export function verifyPluginIsolation() {
  const sources = readTrackedSources(['plugins'], (file) => !file.includes('/node_modules/'))
  const packageNames = new Map()
  for (const { file, text } of sources) {
    if (/^plugins\/[^/]+\/package\.json$/.test(file))
      packageNames.set(getPluginCapture(file), JSON.parse(text).name)
  }
  requireMatches('plugins read', new Set(sources.map(({ file }) => getPluginCapture(file))).size)
  requireMatches('plugin sources read', sources.length)
  failOnFindings('A plugin names another plugin', findPluginCrossings(sources, packageNames))
}

/** The schema files of plugins: a plugin reaches the core through the SDK and declares no schema of its own. */
export function findPluginSchemas(files) {
  return files
    .filter((file) => getPluginCapture(file) && file.endsWith('.proto'))
    .map((file) => ({ file, line: 1, symbol: 'a plugin holds a protobuf schema' }))
}

export function verifyPluginsHoldNoSchema() {
  const listed = runTool('git', ['ls-files', '-z', '--', 'plugins'], {
    cwd: REPO_ROOT,
    encoding: 'utf8',
    maxBuffer: 1 << 28,
  })
  const files = (listed.stdout || '').split('\0').filter(Boolean)
  requireMatches('plugin files read', files.length)
  failOnFindings('A plugin declares its own schema', findPluginSchemas(files))
}

/* ------------------------------- Assignment ------------------------------- */

/** The top-level directories that hold layers of the repository, and the directories that hold none. */
export const LAYER_ROOTS = ['libs', 'plugins', 'apps']
export const AUXILIARY_ROOTS = ['tools', 'tests', 'docs']

/**
 * The modules and files that no layer owns: a Go module or npm package outside the layer roots and the
 * auxiliary roots, a file directly in a layer root, and a plugin directory without a manifest.
 */
export function findUnassignedPaths(files) {
  const found = []
  const known = new Set([...LAYER_ROOTS, ...AUXILIARY_ROOTS])
  const manifestDirs = new Set(
    files
      .filter((file) => /^plugins\/[^/]+\/manifest\.json$/.test(file))
      .map((file) => file.split('/')[1]),
  )
  for (const file of files) {
    const parts = file.split('/')
    const isModule = ['go.mod', 'package.json'].includes(parts[parts.length - 1])
    if (isModule && parts.length > 1 && !known.has(parts[0]))
      found.push({ file, line: 1, symbol: `module in the unassigned directory ${parts[0]}/` })
    if (LAYER_ROOTS.includes(parts[0]) && parts.length === 2 && !parts[1].startsWith('.')) {
      found.push({ file, line: 1, symbol: `file directly in ${parts[0]}/` })
    }
    if (
      parts[0] === 'plugins' &&
      parts.length > 2 &&
      !parts[1].startsWith('.') &&
      !manifestDirs.has(parts[1])
    ) {
      found.push({ file, line: 1, symbol: `plugin ${parts[1]} has no manifest.json` })
    }
  }
  return found
}

export function verifyEveryPathHasALayer() {
  const listed = runTool('git', ['ls-files', '-z'], {
    cwd: REPO_ROOT,
    encoding: 'utf8',
    maxBuffer: 1 << 28,
  })
  const files = (listed.stdout || '').split('\0').filter(Boolean)
  requireMatches('tracked files read', files.length)
  requireMatches(
    'plugin manifests read',
    files.filter((file) => /^plugins\/[^/]+\/manifest\.json$/.test(file)).length,
  )
  failOnFindings('Paths that no layer owns', findUnassignedPaths(files))
}

/* --------------------------------- go.work -------------------------------- */

/** The module directories a go.work file uses, read via `go work edit -json`. */
export function parseWorkspaceUses(text) {
  return (parseGoWork(text).Use ?? []).map(({ DiskPath }) => DiskPath.replace(/^\.\//, ''))
}

/** The disagreement between a go.work file and the directories that hold a go.mod. */
export function findWorkspaceGaps(workText, moduleDirs) {
  const used = new Set(parseWorkspaceUses(workText))
  const found = []
  for (const dir of moduleDirs)
    if (!used.has(dir)) found.push({ file: 'go.work', line: 1, symbol: `missing use ./${dir}` })
  for (const dir of used)
    if (!moduleDirs.includes(dir))
      found.push({ file: 'go.work', line: 1, symbol: `use ./${dir} has no go.mod` })
  return found
}

export function verifyWorkspaceListsEveryModule() {
  const listed = runTool('git', ['ls-files', '-z', '--', 'go.mod', '**/go.mod'], {
    cwd: REPO_ROOT,
    encoding: 'utf8',
  })
  const moduleDirs = (listed.stdout || '')
    .split('\0')
    .filter(Boolean)
    .map((file) => path.posix.dirname(file))
    .filter((dir) => dir !== '.')
  requireMatches('go.mod files read', moduleDirs.length)
  failOnFindings(
    'go.work disagrees with the modules',
    findWorkspaceGaps(fs.readFileSync(path.join(REPO_ROOT, 'go.work'), 'utf8'), moduleDirs),
  )
}

/* -------------------------------- JSON keys ------------------------------- */

function isCamelCaseKey(name) {
  return /^[a-z][a-zA-Z0-9]*$/.test(name)
}

function isSnakeCaseKey(name) {
  return /^[A-Za-z0-9]+_[A-Za-z0-9_]+$/.test(name)
}

function isRpcMethodSignature(node, ts) {
  if (!node.type || !ts.isTypeLiteralNode(node.type)) return false
  const names = node.type.members
    .filter(
      (member) => ts.isPropertySignature(member) && member.name && ts.isIdentifier(member.name),
    )
    .map((member) => member.name.text)
  return names.includes('request') && names.includes('response')
}

function findJsonObjectKeyViolations(file, text) {
  const found = []
  const visit = (value) => {
    if (Array.isArray(value)) {
      for (const item of value) visit(item)
      return
    }
    if (!value || typeof value !== 'object') return
    for (const [key, child] of Object.entries(value)) {
      if (!isCamelCaseKey(key))
        found.push({ file, line: 1, symbol: `JSON key ${JSON.stringify(key)}` })
      visit(child)
    }
  }
  visit(JSON.parse(text))
  return found
}

function findScriptJsonKeyViolations(file, text, lineOffset = 0) {
  const ts = require('typescript')
  const kind = file.endsWith('.tsx') ? ts.ScriptKind.TSX : ts.ScriptKind.TS
  const sourceFile = ts.createSourceFile(file, text, ts.ScriptTarget.Latest, true, kind)
  const isApiFile = /(^|\/)api(\/|\.ts$)/.test(file)
  const found = []
  const checkProperty = (node) => {
    const name =
      node.name && (ts.isIdentifier(node.name) || ts.isStringLiteral(node.name))
        ? node.name.text
        : ''
    if (!name) return
    const isInvalid =
      isSnakeCaseKey(name) ||
      (isApiFile && !isRpcMethodSignature(node, ts) && !isCamelCaseKey(name))
    if (!isInvalid) return
    const line =
      sourceFile.getLineAndCharacterOfPosition(node.name.getStart(sourceFile)).line + 1 + lineOffset
    found.push({ file, line, symbol: `JSON property ${JSON.stringify(name)}` })
  }
  const visit = (node) => {
    if (ts.isPropertySignature(node)) checkProperty(node)
    ts.forEachChild(node, visit)
  }
  visit(sourceFile)
  return found
}

/**
 * Every non-camelCase JSON key in project manifests, API fixtures, and TypeScript JSON shapes.
 */
export function findNonCamelCaseJsonKeys(sources) {
  const found = []
  for (const { file, text } of sources) {
    if (isGenerated(file, text)) continue
    if (file.endsWith('.json')) {
      found.push(...findJsonObjectKeyViolations(file, text))
    } else if (file.endsWith('.vue')) {
      const { parse } = require('@vue/compiler-sfc')
      const { descriptor } = parse(text)
      for (const block of [descriptor.script, descriptor.scriptSetup].filter(Boolean)) {
        found.push(
          ...findScriptJsonKeyViolations(
            file.replace(/\.vue$/, '.ts'),
            block.content,
            block.loc.start.line - 1,
          ),
        )
      }
    } else if (/\.(ts|tsx)$/.test(file)) {
      found.push(...findScriptJsonKeyViolations(file, text))
    }
  }
  return found
}

const PROJECT_JSON_OR_TS = /(\/manifest\.json|\/testdata\/api\/[^/]+\.json|\.(ts|tsx|vue))$/

export function verifyJsonKeysAreCamelCase() {
  const sources = readTrackedSources(
    LAYER_ROOTS,
    (file) => PROJECT_JSON_OR_TS.test(file) && !file.includes('node_modules/'),
  )
  requireMatches('manifests and TypeScript sources read for JSON keys', sources.length)
  failOnFindings('Non-camelCase JSON keys', findNonCamelCaseJsonKeys(sources))
}

export const DISCIPLINE_VERIFIERS = [
  {
    id: 'plugins-isolation-capture',
    scope: 'plugins',
    module: 'plugins',
    name: 'Plugin Isolation (one rule over plugins/(*)/: Go imports and package dependencies name no other plugin)',
    run: verifyPluginIsolation,
  },
  {
    id: 'no-suppressions',
    scope: 'libs',
    module: 'quality',
    name: 'Zero Suppressions (no nolint, eslint-disable, @ts-ignore, @ts-expect-error, stylelint ignores, exclusions, file exemptions, file and package lists in checks; Stryker disable needs a reason and stays under a cap)',
    run: verifyNoSuppressions,
  },
  {
    id: 'plugins-hold-no-schema',
    scope: 'plugins',
    module: 'plugins',
    name: 'Plugins Hold No Schema (no .proto file under plugins/(*)/)',
    run: verifyPluginsHoldNoSchema,
  },
  {
    id: 'every-path-has-a-layer',
    scope: 'libs',
    module: 'quality',
    name: 'Every Module Belongs To A Layer (libs, plugins, apps; fail-closed)',
    run: verifyEveryPathHasALayer,
  },
  {
    id: 'workspace-lists-every-module',
    scope: 'libs',
    module: 'quality',
    name: 'go.work Lists Every Module That Has a go.mod',
    run: verifyWorkspaceListsEveryModule,
  },
  {
    id: 'json-keys-camelcase',
    scope: 'libs',
    module: 'quality',
    name: 'JSON Keys Are camelCase (manifest schemas, API fixtures, and TypeScript JSON types)',
    run: verifyJsonKeysAreCamelCase,
  },
]
