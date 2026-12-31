/**
 * What is under mutation testing, found in the tracked tree.
 *
 * A `go` target is every tracked Go module with a test of its own,
 * run with gomutants. A `ts` target is every workspace package with a
 * `vitest.config.ts` and source under `src/`, and every plugin with a
 * `vitest.config.ts` and source under `frontend/`, run with Stryker against its
 * projects that do not run in a browser. Each target is split into shards by
 * the size of its source, and its files are spread over the shards by weight:
 * a Go file by what mutating it took, a TypeScript file by its lines.
 */
import { readFileSync } from 'node:fs'
import { dirname, join, normalize, relative } from 'node:path'
import { fileURLToPath } from 'node:url'
import { execTool } from '../shared/tools.mjs'

export const root = join(dirname(fileURLToPath(import.meta.url)), '../..')

/** Where runs write their reports, caches and generated configs, relative to the repository. */
export const OUTPUT = '.mutation'

export const GOMUTANTS = 'github.com/gomutants/gomutants@v0.7.2'

/** Lines of source one shard takes, by kind, and the most shards a target is split into. */
export const SHARD_LINES = { go: 2000, ts: 3000 }
export const MAX_SHARDS = 48

/** Whether a path lies in a folder of helpers the tests are built with. */
export const isTestSupport = (path) =>
  /(^|\/)(testing|testsupport|testonly|fixtures|[a-z]+test|[a-z]+fixture)\//.test(path)

/** Whether a repository path is source a `ts` target mutates. */
export const isMutatedSource = (path) =>
  /\.ts$/.test(path) &&
  !isTestSupport(path) &&
  !/\.(test|stories|d)\.ts$/.test(path) &&
  !/(^|\/)(index|types|main)\.ts$/.test(path) &&
  /\/(src|frontend)\//.test(path)

const GENERATED_GO = /^\/\/ Code generated .* DO NOT EDIT\.\r?$/m

/** Whether Go source carries the generated-code header before its package clause. */
export const isGeneratedGoSource = (source) => {
  const pkg = source.search(/^\s*package\s+/m)
  return GENERATED_GO.test(pkg === -1 ? source : source.slice(0, pkg))
}

/** Whether a repository path is Go source gomutants mutates. */
export const isMutatedGo = (path) =>
  /\.go$/.test(path) &&
  !/_test\.go$/.test(path) &&
  !/(^|\/)testdata\//.test(path) &&
  !isTestSupport(path)

/** Whether a tracked Go file is source gomutants mutates. */
export const isMutatedGoFile = (repoPath) =>
  isMutatedGo(repoPath) && !isGeneratedGoSource(readFileSync(join(root, repoPath), 'utf8'))

/**
 * Maps each `{ item, weight }` entry to a 1-based shard of `count`,
 * placing the heaviest entries first into the lightest shard and breaking ties
 * by item name.
 */
export const assignShards = (entries, count) => {
  const sorted = [...entries].sort(
    (a, b) => b.weight - a.weight || (a.item < b.item ? -1 : a.item > b.item ? 1 : 0),
  )
  const loads = Array.from({ length: count }, () => 0)
  const owners = new Map()
  for (const { item, weight } of sorted) {
    let lightest = 0
    for (let index = 1; index < count; index++) {
      if (loads[index] < loads[lightest]) lightest = index
    }
    loads[lightest] += weight
    owners.set(item, lightest + 1)
  }
  return owners
}

/** The items of shard `index` of `count`, balanced by weight. */
export const pickShard = (entries, index, count) => {
  const owners = assignShards(entries, count)
  return entries.filter((one) => owners.get(one.item) === index).map((one) => one.item)
}

/**
 * The weights of a Go target's files from the milliseconds its cache records
 * for each file's mutants, `costs`. A file with no recorded mutant weighs its
 * lines at the milliseconds per line of the files that have them; with no
 * cost recorded at all a file weighs its lines.
 */
export const weighByCost = (weights, costs) => {
  let measured = 0
  let lines = 0
  for (const one of weights) {
    if (!costs.has(one.item)) continue
    measured += costs.get(one.item)
    lines += one.weight
  }
  if (lines === 0) return weights
  return weights.map((one) => ({
    item: one.item,
    weight: costs.get(one.item) ?? Math.round((one.weight * measured) / lines),
  }))
}

export const getShardCount = (kind, lines) =>
  Math.min(MAX_SHARDS, Math.max(1, Math.ceil(lines / SHARD_LINES[kind])))

/**
 * Names for targets found at these folders: the repository path with
 * dashes, and the kind appended where one folder holds both.
 */
export const nameTargets = (found) => {
  const kinds = new Map()
  for (const one of found) kinds.set(one.at, (kinds.get(one.at) ?? 0) + 1)
  return found.map((one) => {
    const base = one.at.replaceAll('/', '-')
    return { ...one, name: kinds.get(one.at) > 1 ? `${base}-${one.kind}` : base }
  })
}

/**
 * Folders outside `at` that the tests read, from the relative specifiers in
 * their source: `../../shared/protocol/testdata/templates.json` from a test in `at`
 * keeps `…/protocol/testdata`, and a specifier naming one of `folders` keeps
 * that folder. A package's src folder also brings its sibling locales folder.
 */
export const findTestdata = (at, tests, folders = new Set()) => {
  const kept = new Set()
  for (const { path, source } of tests) {
    for (const [, specifier] of source.matchAll(/['"](\.\.?\/[^'"?]+)(?:\?[^'"]*)?['"]/g)) {
      const resolved = normalize(join(dirname(path), specifier)).replace(/\/$/, '')
      if (resolved === at || resolved.startsWith(`${at}/`) || resolved.startsWith('..')) continue
      const folder = folders.has(resolved) ? resolved : dirname(resolved)
      kept.add(folder)
      if (folder.endsWith('/src')) {
        const locales = join(dirname(folder), 'locales')
        if (folders.has(locales)) kept.add(locales)
      }
    }
  }
  const sorted = [...kept].sort((a, b) => a.localeCompare(b))
  return sorted.filter(
    (one) => !sorted.some((other) => other !== one && one.startsWith(`${other}/`)),
  )
}

const RELATIVE_IMPORT = /\b(?:from|import)\s*\(?\s*['"](\.\.?\/[^'"?]+)['"]/g

/**
 * A config and the tracked files it reaches through relative imports, each with its source.
 * Vite bundles a config with every file it imports before a test runs, so a Storybook config
 * that the Vitest config imports, and what that imports, belong in the sandbox too.
 */
export const listImportedFiles = (config, tracked, read) => {
  const found = new Map()
  const pending = [config]
  while (pending.length > 0) {
    const path = pending.pop()
    if (found.has(path)) continue
    const source = read(path)
    found.set(path, source)
    for (const [, specifier] of source.matchAll(RELATIVE_IMPORT)) {
      const base = normalize(join(dirname(path), specifier))
      const next = [base, `${base}.ts`, `${base}.mts`, `${base}.js`, `${base}.mjs`, `${base}/index.ts`].find(
        (candidate) => tracked.has(candidate),
      )
      if (next !== undefined) pending.push(next)
    }
  }
  return [...found].map(([path, source]) => ({ path, source }))
}

/* -------------------------------- Discovery ------------------------------- */

const listTrackedFiles = () =>
  execTool('git', ['ls-files'], {
    cwd: root,
    encoding: 'utf8',
    maxBuffer: 64 * 1024 * 1024,
  })
    .split('\n')
    .filter(Boolean)

const countFileLines = (path) => readFileSync(join(root, path), 'utf8').split('\n').length

const sumLines = (weights) => weights.reduce((sum, one) => sum + one.weight, 0)

const isUnder = (path, at) => path.startsWith(`${at}/`)

const findGoTargets = (tracked) => {
  const modules = tracked.filter((path) => path.endsWith('/go.mod')).map(dirname)
  const getOwner = (path) =>
    modules.filter((at) => isUnder(path, at)).sort((a, b) => b.length - a.length)[0]
  return modules
    .map((at) => {
      const files = tracked.filter((path) => path.endsWith('.go') && getOwner(path) === at)
      const sources = files.filter(isMutatedGoFile)
      const weights = sources.map((path) => ({
        item: relative(at, path),
        weight: countFileLines(path),
      }))
      return {
        kind: 'go',
        at,
        lines: sumLines(weights),
        weights,
        testdata: [],
        hasTests: files.some((path) => path.endsWith('_test.go')),
      }
    })
    .filter((one) => one.hasTests && one.lines > 0)
    .map(({ hasTests: _, ...one }) => one)
}

const readWorkspaces = () => {
  const { workspaces } = JSON.parse(readFileSync(join(root, 'package.json'), 'utf8'))
  return workspaces.map(
    (glob) => new RegExp(`^${glob.replaceAll('.', '\\.').replaceAll('*', '[^/]+')}$`),
  )
}

const listFolders = (tracked) => {
  const folders = new Set()
  for (const path of tracked) {
    for (let dir = dirname(path); dir !== '.' && !folders.has(dir); dir = dirname(dir)) {
      folders.add(dir)
    }
  }
  return folders
}

/** The folder under `at` that holds the source of a `ts` target, or null where `at` is no `ts` target. */
const getSourceFolder = (at, tracked, workspaces) => {
  if (workspaces.some((pattern) => pattern.test(at)) && tracked.includes(`${at}/package.json`)) {
    return 'src'
  }
  return /^plugins\/[^/]+$/.test(at) ? 'frontend' : null
}

const findTsTargets = (tracked) => {
  const workspaces = readWorkspaces()
  const folders = listFolders(tracked)
  const trackedSet = new Set(tracked)
  const readSource = (path) => readFileSync(join(root, path), 'utf8')
  return tracked
    .filter((path) => path.endsWith('/vitest.config.ts'))
    .map(dirname)
    .map((at) => ({ at, source: getSourceFolder(at, tracked, workspaces) }))
    .filter((one) => one.source !== null)
    .map(({ at, source }) => {
      const config = `${at}/vitest.config.ts`
      const sources = tracked.filter(
        (path) => isUnder(path, `${at}/${source}`) && isMutatedSource(path),
      )
      const tests = [
        ...tracked
          .filter(
            (path) =>
              isUnder(path, at) &&
              (/\.test\.ts$/.test(path) || (isTestSupport(path) && /\.ts$/.test(path))),
          )
          .map((path) => ({ path, source: readSource(path) })),
        ...listImportedFiles(config, trackedSet, readSource),
      ]
      if (tests.some((one) => one.path === config && one.source.includes('@numen/workbench/vite'))) {
        tests.push({
          path: config,
          source: readFileSync(join(root, 'libs/ui/workbench/src/vite.ts'), 'utf8'),
        })
      }
      const weights = sources.map((item) => ({ item, weight: countFileLines(item) }))
      return {
        kind: 'ts',
        at,
        source,
        lines: sumLines(weights),
        weights,
        testdata: findTestdata(at, tests, folders),
      }
    })
    .filter((one) => one.lines > 0)
}

let found = null
const weightsByTarget = new Map()

/**
 * Every target, with `name`, `kind`, `at`, `shards`, the `testdata` folders its
 * tests read and, for a `ts` target, the `source` folder under `at`.
 */
export const getTargets = () => {
  if (found) return found
  const tracked = listTrackedFiles()
  const named = nameTargets([...findGoTargets(tracked), ...findTsTargets(tracked)])
  for (const one of named) weightsByTarget.set(one.name, one.weights)
  found = named
    .map(({ lines, weights: _, ...one }) => ({ ...one, shards: getShardCount(one.kind, lines) }))
    .sort((a, b) => a.name.localeCompare(b.name))
  return found
}

/**
 * Map from each mutated file of `target` to its 1-based shard index: a Go
 * file by its module-relative path, a TypeScript file by its repository path.
 * `costs` weighs Go files (see weighByCost).
 */
export const getShardOwners = (target, count = target.shards, costs = new Map()) => {
  getTargets()
  const weights = weightsByTarget.get(target.name) ?? []
  return assignShards(target.kind === 'go' ? weighByCost(weights, costs) : weights, count)
}

/**
 * Go package patterns relative to a module, from a list split by spaces or
 * commas: `.`, `./...`, `./domain/vector` or `./domain/vector/...`.
 */
export const parsePackages = (text = '') => {
  const patterns = text.split(/[\s,]+/).filter(Boolean)
  const invalid = patterns.find((one) => !/^\.(\/[\w-][\w.-]*)*(\/\.\.\.)?$/.test(one))
  if (invalid) {
    throw new Error(
      `${invalid} is not a package pattern relative to the module, such as ./domain/vector/...`,
    )
  }
  return patterns
}

export const getTarget = (name) => {
  const targets = getTargets()
  const target = targets.find((one) => one.name === name)
  if (!target) {
    throw new Error(
      `no mutation target called ${name}; the targets are ${targets.map((one) => one.name).join(', ')}`,
    )
  }
  return target
}

/**
 * Gitignore patterns that drop everything from the sandbox except `kept`,
 * each kept folder re-included level by level from the root.
 */
export const keepOnly = (kept) => {
  const patterns = ['/*']
  const seen = new Set()
  for (const path of kept) {
    const parts = path.split('/')
    for (let depth = 1; depth <= parts.length; depth++) {
      const prefix = parts.slice(0, depth).join('/')
      if (seen.has(prefix)) continue
      seen.add(prefix)
      patterns.push(`!/${prefix}`)
      if (depth < parts.length) patterns.push(`/${prefix}/*`)
    }
  }
  return patterns
}
