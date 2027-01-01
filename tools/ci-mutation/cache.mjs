#!/usr/bin/env node
/**
 * One cache per target, merged from what its shards wrote.
 *
 *   node cache.mjs <target> <dir>
 *
 * Every shard reads the target's cache from `.mutation/cache/` and
 * writes it back with its own results. `<dir>` holds the file each shard
 * wrote, named by the shard: `<shard name>.gomutants.json` or
 * `<shard name>.stryker.json`, and beside a Go shard's cache
 * `<shard name>.paths.json`, the paths its gomutants run keyed the files by.
 * Each file is taken from the shard
 * that holds it under the current count, and from the previous cache when that
 * shard left nothing. A Go file belongs to the shard it is placed in by the
 * time the previous cache records for its mutants, as every shard placed it.
 */
import { existsSync, mkdirSync, readFileSync, writeFileSync } from 'node:fs'
import { basename, dirname, join } from 'node:path'
import { listShards } from './shards.mjs'
import { OUTPUT, getShardOwners, getTarget, root } from './targets.mjs'

/** The name of a target's cache file, as each tool writes it, or of a shard's copy of it. */
export const getCacheFile = (target, name = target.name) =>
  `${name}.${target.kind === 'go' ? 'gomutants' : 'stryker'}.json`

/** The name of the file a Go run writes beside its cache: each path gomutants keys a file by, mapped to the module-relative path. */
export const getRunPathsFile = (name) => `${name}.paths.json`

/* ---------------------------------- Go ------------------------------------ */

/** The fields gomutants compares before it reuses any entry of a cache. */
const GO_IDENTITY = [
  'schema_version',
  'go_module',
  'tool_version',
  'build_tags',
  'test_flags',
  'go_toolchain',
]

const getGoIdentity = (cache) => JSON.stringify(GO_IDENTITY.map((field) => cache[field] ?? ''))

/** The milliseconds a module-keyed gomutants cache records for the mutants of each file. */
export const readGoCosts = (cache) => {
  const costs = new Map()
  for (const entry of cache?.entries ?? []) {
    costs.set(entry.rel_file, (costs.get(entry.rel_file) ?? 0) + (entry.duration_ms ?? 0))
  }
  return costs
}

/**
 * The import path prefix the packages of a gomutants run share, as gomutants
 * finds it: the first path, cut at its last `/` until every other path starts
 * with it.
 */
export const getGoCommonPrefix = (importPaths) => {
  let prefix = importPaths[0] ?? ''
  for (const path of importPaths.slice(1)) {
    while (!path.startsWith(prefix)) {
      const slash = prefix.lastIndexOf('/')
      if (slash === -1) return ''
      prefix = prefix.slice(0, slash)
    }
  }
  return prefix
}

/**
 * The path gomutants keys each file of a run by, mapped to the file's
 * module-relative path. gomutants keys a file relative to the import path
 * prefix of the run's packages, so a run of one package keys a file by its
 * name alone. `packages` are `{ importPath, files }` in the order the run is
 * given them, with module-relative `files`. A path two files would share is
 * left out.
 */
export const mapGoRunPaths = (packages) => {
  const prefix = getGoCommonPrefix(packages.map((one) => one.importPath))
  const byRun = new Map()
  const shared = new Set()
  for (const { importPath, files } of packages) {
    const isUnder = prefix !== '' && importPath.startsWith(prefix)
    const sub = importPath.slice(prefix.length).replace(/^\//, '')
    for (const file of files) {
      const name = basename(file)
      const runPath = !isUnder ? file : sub === '' ? name : `${sub}/${name}`
      if (byRun.has(runPath)) shared.add(runPath)
      byRun.set(runPath, file)
    }
  }
  for (const one of shared) byRun.delete(one)
  return Object.fromEntries(byRun)
}

/** A module-keyed gomutants cache reduced to the files of a run and keyed as the run keys them. */
export const toGoRunCache = (cache, runPaths, isTargeted = false) => {
  const byFile = new Map(Object.entries(runPaths).map(([runPath, file]) => [file, runPath]))
  return {
    ...cache,
    entries: (cache.entries ?? [])
      .filter((entry) => byFile.has(entry.rel_file))
      .filter((entry) => !isTargeted || entry.status !== 'TIMED OUT')
      .map((entry) => ({ ...entry, rel_file: byFile.get(entry.rel_file) })),
  }
}

/** The gomutants cache of a run keyed by module-relative paths, without entries of files the run did not hold. */
export const toGoModuleCache = (cache, runPaths) => ({
  ...cache,
  entries: (cache.entries ?? [])
    .filter((entry) => Object.hasOwn(runPaths, entry.rel_file))
    .map((entry) => ({ ...entry, rel_file: runPaths[entry.rel_file] })),
})

/**
 * The gomutants cache of a target: each shard's entries for its own files,
 * and the previous entries for the files of shards that wrote nothing.
 * `owners` maps each module-relative file to its 1-based shard index; `outputs` are
 * `{ index, cache }`. The coverage profile belongs to one shard's package set
 * and is left out.
 */
export const mergeGoCaches = (owners, previous, outputs) => {
  const newest = outputs.at(-1)?.cache ?? previous
  if (!newest) return null
  const identity = getGoIdentity(newest)
  const current = outputs.filter((one) => getGoIdentity(one.cache) === identity)
  const ran = new Set(current.map((one) => one.index))
  const getOwner = (entry) => owners.get(entry.rel_file)
  const carried =
    previous && getGoIdentity(previous) === identity
      ? (previous.entries ?? []).filter((entry) => {
          const owner = getOwner(entry)
          return owner !== undefined && !ran.has(owner)
        })
      : []
  const fresh = current.flatMap(({ index, cache }) =>
    (cache.entries ?? []).filter((entry) => getOwner(entry) === index),
  )
  const { coverage_key: _key, coverage_profile: _profile, entries: _entries, ...meta } = newest
  return { ...meta, entries: [...carried, ...fresh] }
}

/* ------------------------------- TypeScript ------------------------------- */

/** A test's identity across reports, as Stryker's incremental differ forms it. */
const getTestKey = (file, test) => {
  const start = test.location?.start ?? { line: 0, column: 0 }
  return `${file}@${start.line}:${start.column}\n${test.name}`
}

/**
 * The Stryker incremental report of a target. Files come from the shard that
 * holds them, or from the previous report when that shard wrote nothing. Test
 * ids are numbered anew; a test is kept, and named by a mutant, only where
 * its file's recorded source equals `readSource(file)`, the source now.
 */
export const mergeStrykerReports = (owners, previous, outputs, readSource) => {
  const newest = outputs.at(-1)?.report ?? previous
  if (!newest) return null
  const ran = new Set(outputs.map((one) => one.index))
  const sources = [
    ...(previous
      ? [{ report: previous, isOwner: (owner) => owner !== undefined && !ran.has(owner) }]
      : []),
    ...outputs.map(({ index, report }) => ({ report, isOwner: (owner) => owner === index })),
  ]

  const testFiles = {}
  const ids = new Map()
  const keysBySource = sources.map(({ report }) => {
    const keys = new Map()
    for (const [file, testFile] of Object.entries(report.testFiles ?? {})) {
      const now = readSource(file)
      if (now === undefined || testFile.source !== now) continue
      testFiles[file] ??= { source: now, tests: [] }
      for (const test of testFile.tests) {
        const key = getTestKey(file, test)
        keys.set(test.id, key)
        if (ids.has(key)) continue
        ids.set(key, String(ids.size))
        testFiles[file].tests.push({ ...test, id: ids.get(key) })
      }
    }
    return keys
  })

  const files = {}
  sources.forEach(({ report, isOwner }, at) => {
    const remap = (testIds) =>
      testIds?.map((id) => ids.get(keysBySource[at].get(id))).filter((id) => id !== undefined)
    for (const [file, result] of Object.entries(report.files ?? {})) {
      if (!isOwner(owners.get(file))) continue
      files[file] = {
        ...result,
        mutants: result.mutants.map((mutant) => ({
          ...mutant,
          killedBy: remap(mutant.killedBy),
          coveredBy: remap(mutant.coveredBy),
        })),
      }
    }
  })
  return { ...newest, files, testFiles }
}

/** A Stryker report reduced to the files a run mutated. */
export const keepFiles = (report, mutated) => {
  const kept = new Set(mutated)
  return {
    ...report,
    files: Object.fromEntries(
      Object.entries(report.files ?? {}).filter(([file]) => kept.has(file)),
    ),
  }
}

/* ---------------------------------- Main ---------------------------------- */

const readJson = (path) => (existsSync(path) ? JSON.parse(readFileSync(path, 'utf8')) : null)

const readSource = (file) => {
  const path = join(root, file)
  return existsSync(path) ? readFileSync(path, 'utf8') : undefined
}

/**
 * Merges the shard caches in `dir` over the cache at `path` and writes the
 * result to `path`.
 */
export const writeMergedCache = (target, dir, path) => {
  const previous = readJson(path)
  const owners = getShardOwners(target, target.shards, readGoCosts(target.kind === 'go' ? previous : null))
  const outputs = listShards(target.name)
    .map((shard) => {
      const data = readJson(join(dir, getCacheFile(target, shard.name)))
      // Each Go coverage profile belongs to one shard. Release it before reading the next cache.
      if (target.kind === 'go' && data) delete data.coverage_profile
      const runPaths = readJson(join(dir, getRunPathsFile(shard.name)))
      return {
        index: Number(shard.shard.split('/')[0]),
        data: data && runPaths ? toGoModuleCache(data, runPaths) : data,
      }
    })
    .filter((one) => one.data !== null)
  const merged =
    target.kind === 'go'
      ? mergeGoCaches(
          owners,
          previous,
          outputs.map(({ index, data }) => ({ index, cache: data })),
        )
      : mergeStrykerReports(
          owners,
          previous,
          outputs.map(({ index, data }) => ({ index, report: data })),
          readSource,
        )
  console.log(
    `${target.name}: ${outputs.length} of ${target.shards} shard caches merged${previous ? ' over the previous cache' : ''}`,
  )
  if (merged) {
    mkdirSync(dirname(path), { recursive: true })
    writeFileSync(path, JSON.stringify(merged))
  }
}

const main = () => {
  const [name, dir] = process.argv.slice(2)
  if (!name || !dir) throw new Error('usage: cache.mjs <target> <dir>')
  const target = getTarget(name)
  writeMergedCache(target, dir, join(root, OUTPUT, 'cache', getCacheFile(target)))
}

if (process.argv[1] === new URL(import.meta.url).pathname) main()
