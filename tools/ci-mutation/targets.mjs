/**
 * What is under mutation testing, found in the tracked tree.
 *
 * A `go` target is every tracked Go module with a test of its own,
 * run with gomutants. A `ts` target is every workspace package with a
 * `vitest.config.ts` and source under `src/`, and every plugin with a
 * `vitest.config.ts` and source under `frontend/`, run with Stryker against its
 * projects that do not run in a browser. Each target is split into shards by
 * the size of its source.
 */
import { readFileSync } from 'node:fs'
import { dirname, join, normalize } from 'node:path'
import { fileURLToPath } from 'node:url'
import { execTool } from '../shared/tools.mjs'

export const root = join(dirname(fileURLToPath(import.meta.url)), '../..')

/** Where runs write their reports, caches and generated configs, relative to the repository. */
export const OUTPUT = '.mutation'

export const GOMUTANTS = 'github.com/gomutants/gomutants@v0.7.2'

/** Lines of source one shard takes, by kind, and the most shards a target is split into. */
export const SHARD_LINES = { go: 6000, ts: 4500 }
export const MAX_SHARDS = 16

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
  !/\.pb\.go$/.test(path) &&
  !/[._]connect\.go$/.test(path) &&
  !/(^|\/)testdata\//.test(path) &&
  !isTestSupport(path)

/** Whether a tracked Go file is source gomutants mutates. */
export const isMutatedGoFile = (repoPath) =>
  isMutatedGo(repoPath) && !isGeneratedGoSource(readFileSync(join(root, repoPath), 'utf8'))

const hash = (text) => {
  let value = 2166136261
  for (const char of text) value = Math.imul(value ^ char.codePointAt(0), 16777619) >>> 0
  return value
}

/**
 * The shard of `count`, numbered from 1, that holds an item. It depends on the
 * item's name and the count only, so adding an item moves no other.
 */
export const getShardOf = (item, count) => (hash(item) % count) + 1

/** The items of shard `index` of `count`. */
export const pickShard = (items, index, count) =>
  items.filter((item) => getShardOf(item, count) === index)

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
 * that folder.
 */
export const findTestdata = (at, tests, folders = new Set()) => {
  const kept = new Set()
  for (const { path, source } of tests) {
    for (const [, specifier] of source.matchAll(/['"](\.\.?\/[^'"?]+)(?:\?[^'"]*)?['"]/g)) {
      const resolved = normalize(join(dirname(path), specifier)).replace(/\/$/, '')
      if (resolved === at || resolved.startsWith(`${at}/`) || resolved.startsWith('..')) continue
      kept.add(folders.has(resolved) ? resolved : dirname(resolved))
    }
  }
  const sorted = [...kept].sort((a, b) => a.localeCompare(b))
  return sorted.filter(
    (one) => !sorted.some((other) => other !== one && one.startsWith(`${other}/`)),
  )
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

const countLines = (paths) =>
  paths.reduce((sum, path) => sum + readFileSync(join(root, path), 'utf8').split('\n').length, 0)

const isUnder = (path, at) => path.startsWith(`${at}/`)

const findGoTargets = (tracked) => {
  const modules = tracked.filter((path) => path.endsWith('/go.mod')).map(dirname)
  const getOwner = (path) =>
    modules.filter((at) => isUnder(path, at)).sort((a, b) => b.length - a.length)[0]
  return modules
    .map((at) => {
      const files = tracked.filter((path) => path.endsWith('.go') && getOwner(path) === at)
      const sources = files.filter(isMutatedGoFile)
      return {
        kind: 'go',
        at,
        lines: countLines(sources),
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
      const tests = tracked
        .filter(
          (path) =>
            isUnder(path, at) &&
            (/\.test\.ts$/.test(path) || (isTestSupport(path) && /\.ts$/.test(path)) || path === config),
        )
        .map((path) => ({ path, source: readFileSync(join(root, path), 'utf8') }))
      if (tests.some((one) => one.path === config && one.source.includes('@numen/workbench/vite'))) {
        tests.push({
          path: config,
          source: readFileSync(join(root, 'libs/ui/workbench/src/vite.ts'), 'utf8'),
        })
      }
      return {
        kind: 'ts',
        at,
        source,
        lines: countLines(sources),
        testdata: findTestdata(at, tests, folders),
      }
    })
    .filter((one) => one.lines > 0)
}

let found = null

/**
 * Every target, with `name`, `kind`, `at`, `shards`, the `testdata` folders its
 * tests read and, for a `ts` target, the `source` folder under `at`.
 */
export const getTargets = () => {
  if (found) return found
  const tracked = listTrackedFiles()
  found = nameTargets([...findGoTargets(tracked), ...findTsTargets(tracked)])
    .map(({ lines, ...one }) => ({ ...one, shards: getShardCount(one.kind, lines) }))
    .sort((a, b) => a.name.localeCompare(b.name))
  return found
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
