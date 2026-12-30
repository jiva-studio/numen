#!/usr/bin/env node
/**
 * Runs mutation testing on one shard of a target and writes its report in the
 * Stryker schema to `.mutation/reports/`.
 *
 *   node mutate.mjs <target> [--shard 2/8] [--packages './domain/vector/... ./usecase/vault']
 *   node mutate.mjs --file <path>
 *
 * The target's cache in `.mutation/cache/`, which every shard of the
 * target reads and writes, supplies the results whose code and covering tests
 * are unchanged, and the time each Go file's mutants took, by which the files
 * are spread over the shards. With `NUMEN_MUTATION_FRESH=true` the cache
 * spreads the files and every mutant is measured again.
 *
 * `--packages` limits a Go target to the packages its patterns match.
 *
 * `--file` mutates one source file of whichever target holds it, with no cache,
 * and prints the mutants its tests do not notice.
 */
import { existsSync, mkdirSync, readFileSync, readdirSync, rmSync, writeFileSync } from 'node:fs'
import { availableParallelism } from 'node:os'
import { dirname, join, relative, resolve } from 'node:path'
import {
  getCacheFile,
  getRunPathsFile,
  keepFiles,
  mapGoRunPaths,
  readGoCosts,
  toGoRunCache,
} from './cache.mjs'
import { readMutants } from './report.mjs'
import { execTool, runTool } from '../shared/tools.mjs'
import {
  GOMUTANTS,
  OUTPUT,
  assignShards,
  getShardOwners,
  getTarget,
  getTargets,
  isMutatedGo,
  isMutatedGoFile,
  isMutatedSource,
  parsePackages,
  root,
} from './targets.mjs'

/** The target holding a repository path: the deepest one of the file's kind. */
export const findTarget = (targets, path) => {
  const kind = path.endsWith('.go') ? 'go' : 'ts'
  const holding = targets
    .filter((one) => one.kind === kind && path.startsWith(`${one.at}/`))
    .sort((a, b) => b.at.length - a.at.length)[0]
  if (!holding) throw new Error(`no mutation target holds ${path}`)
  return holding
}

const parseArgs = (argv) => {
  if (argv[0] === '--file') {
    const file = relative(root, resolve(argv[1] ?? ''))
    const isGo = isMutatedGo(file) && (!existsSync(join(root, file)) || isMutatedGoFile(file))
    if (!isGo && !isMutatedSource(file)) {
      throw new Error(`${file} is not source a target mutates`)
    }
    return { target: findTarget(getTargets(), file), shard: [1, 1], file, packages: [] }
  }
  const [name, ...rest] = argv
  if (!name) {
    throw new Error('usage: mutate.mjs <target> [--shard k/n] [--packages <patterns>] | --file <path>')
  }
  const options = { target: getTarget(name), shard: [1, 1], file: null, packages: [] }
  for (let at = 0; at < rest.length; at += 2) {
    if (rest[at] === '--shard') options.shard = rest[at + 1].split('/').map(Number)
    else if (rest[at] === '--packages') options.packages = parsePackages(rest[at + 1])
    else throw new Error(`unknown option ${rest[at]}`)
  }
  if (options.packages.length > 0 && options.target.kind !== 'go') {
    throw new Error(`--packages applies to Go targets only, not ${name}`)
  }
  const [index, count] = options.shard
  if (!(index >= 1 && index <= count)) throw new Error(`no shard ${index} of ${count}`)
  return options
}

export const getRunName = (target, [index, count]) =>
  count > 1 ? `${target.name}-${index}-of-${count}` : target.name

const getWorkers = () => Number(process.env.NUMEN_MUTATION_WORKERS) || availableParallelism()

const run = (command, args, options) => {
  console.log(`$ ${command} ${args.join(' ')}`)
  const result = runTool(command, args, { stdio: 'inherit', ...options })
  if (result.error) throw result.error
  return result.status ?? 1
}

/* ---------------------------------- Go ------------------------------------ */

const escapeRegex = (text) => text.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')

const toExcludePattern = (path) => `^${escapeRegex(path)}$`

/**
 * Parses `go list` output into module packages holding mutated Go source,
 * with the module-relative path of each of their files and of the non-mutated
 * ones to exclude.
 */
export const collectGoPackages = (targetAt, listed, isMutated = isMutatedGoFile) => {
  const at = join(root, targetAt)
  const entries = []
  for (const line of listed.split('\n')) {
    const [dir, ...files] = line.split(' ').filter(Boolean)
    if (!dir || files.length === 0) continue
    const relDir = relative(at, dir)
    const pkg = dir === at ? '.' : `./${relDir}`
    const paths = files.map((file) => (relDir ? join(relDir, file) : file))
    const excluded = paths.filter((rel) => !isMutated(join(targetAt, rel)))
    if (excluded.length < paths.length) entries.push({ pkg, files: paths, excluded })
  }
  return entries.sort((a, b) => (a.pkg < b.pkg ? -1 : a.pkg > b.pkg ? 1 : 0))
}

/**
 * Selects the items belonging to shard `index` of `count`, placing tracked
 * items by `owners` and balancing any extra untracked items across shards by
 * their lines.
 */
export const selectShardItems = (items, owners, index, count, getLines) => {
  const extra = items.filter((item) => !owners.has(item))
  const extraOwners =
    extra.length > 0
      ? assignShards(
          extra.map((item) => ({ item, weight: getLines(item) })),
          count,
        )
      : null
  return items.filter((item) => (owners.get(item) ?? extraOwners?.get(item)) === index)
}

const countLines = (path) => readFileSync(join(root, path), 'utf8').split('\n').length

/**
 * The part of the listed packages one shard mutates: the packages holding a
 * file of `selected`, the patterns of their other files, which the run
 * excludes, and the files the run keys, mapped to module paths. `entries`
 * are `collectGoPackages` output; `module` is the module path.
 */
export const pickGoFiles = (entries, selected, module) => {
  const kept = entries
    .map((one) => ({ ...one, own: one.files.filter((file) => selected.has(file)) }))
    .filter((one) => one.own.length > 0)
  return {
    packages: kept.map((one) => one.pkg),
    others: kept
      .flatMap((one) => one.files.filter((file) => !selected.has(file)))
      .map(toExcludePattern),
    runPaths: mapGoRunPaths(
      kept.map((one) => ({
        importPath: one.pkg === '.' ? module : `${module}/${one.pkg.slice(2)}`,
        files: one.own,
      })),
    ),
  }
}

const getGoShard = (target, [index, count], patterns, costs) => {
  const at = join(root, target.at)
  const listed = execTool(
    'go',
    ['list', '-f', '{{.Dir}} {{join .GoFiles " "}}', ...(patterns.length > 0 ? patterns : ['./...'])],
    { cwd: at, encoding: 'utf8' },
  )
  const entries = collectGoPackages(target.at, listed)
  if (patterns.length > 0 && entries.length === 0) {
    throw new Error(`${patterns.join(' ')} matches no package of ${target.name} with mutated source`)
  }
  const mutated = entries.flatMap((one) =>
    one.files.filter((file) => !one.excluded.includes(file)),
  )
  const selected = selectShardItems(
    mutated,
    getShardOwners(target, count, costs),
    index,
    count,
    (file) => countLines(join(target.at, file)),
  )
  return pickGoFiles(entries, new Set(selected), readGoModule(target.at))
}

const readGoModule = (targetAt) => {
  const module = readFileSync(join(root, targetAt, 'go.mod'), 'utf8').match(/^module\s+(\S+)/m)?.[1]
  if (!module) throw new Error(`${targetAt}/go.mod names no module`)
  return module
}

/** The package of one Go file, and patterns for the other files of that package. */
const getGoFile = (target, file) => {
  const own = relative(target.at, file)
  const dir = dirname(own)
  const others = readdirSync(join(root, target.at, dir))
    .map((name) => (dir === '.' ? name : join(dir, name)))
    .filter((path) => /\.go$/.test(path) && !/_test\.go$/.test(path) && path !== own)
    .map(toExcludePattern)
  return { packages: [dir === '.' ? '.' : `./${dir}`], others }
}

/** Builds the `go` command arguments for running gomutants on a set of packages. */
export const createGoArgs = ({ packages, others, report, cache, result, workers, isFile }) => {
  const args = ['run', GOMUTANTS, '-w', String(workers), '-q', '--timeout-coefficient', '2']
  args.push(isFile ? '--cache=off' : `--cache=${cache}`)
  if (others.length > 0) args.push('-exclude-files', others.join(','))
  args.push(
    '--integration',
    '--detect-equivalent',
    '--test-flags=-short',
    '-o',
    result,
    '-stryker-output',
    report,
  )
  args.push('-html-output', report.replace(/\.json$/, '.html'))
  return [...args, ...packages]
}

/**
 * Keys the cache by the paths the run keys its files by, and writes those
 * paths beside it for the merge, which keys the cache by module paths again.
 */
const keyCacheByRun = (cache, runPaths, runPathsFile, isTargeted) => {
  writeFileSync(runPathsFile, JSON.stringify(runPaths))
  if (existsSync(cache)) {
    writeFileSync(
      cache,
      JSON.stringify(toGoRunCache(JSON.parse(readFileSync(cache, 'utf8')), runPaths, isTargeted)),
    )
  }
}

const runGo = (
  target,
  shard,
  { report, cache, result, runPaths: runPathsFile },
  file,
  patterns,
  costs,
) => {
  const { packages, others, runPaths } = file
    ? getGoFile(target, file)
    : getGoShard(target, shard, patterns, costs)
  if (packages.length === 0) return null
  if (runPaths) keyCacheByRun(cache, runPaths, runPathsFile, patterns.length > 0)
  // A mutant is cut off at twice its package's baseline test time.
  const args = createGoArgs({
    packages,
    others,
    report,
    cache,
    result,
    workers: getWorkers(),
    isFile: Boolean(file),
  })
  return run('go', args, { cwd: join(root, target.at) })
}

/* ------------------------------- TypeScript ------------------------------- */

const listSources = (target) =>
  readdirSync(join(root, target.at, target.source), { recursive: true })
    .map((file) => join(target.at, target.source, file))
    .filter(isMutatedSource)
    .sort()

/**
 * A Vitest config for the target's tests that do not run in a browser, written
 * where Stryker's sandbox keeps it and rooted at the package.
 */
export const renderVitestConfig = (at) => {
  const up = `../../${at}`
  return [
    "import { fileURLToPath, URL } from 'node:url'",
    "import { defineConfig } from 'vitest/config'",
    `import base from '${up}/vitest.config.ts'`,
    '',
    'const isBrowser = (project) => Boolean(project?.test?.browser?.enabled)',
    'const projects = base.test?.projects',
    '',
    'export default defineConfig({',
    '  ...base,',
    `  root: fileURLToPath(new URL('${up}/', import.meta.url)),`,
    '  test: {',
    '    ...base.test,',
    "    ...(projects ? { projects: projects.filter((one) => typeof one === 'object' && !isBrowser(one)) } : {}),",
    '  },',
    '})',
    '',
  ].join('\n')
}

/** An ES module whatever the package declares, so the configs it imports load as they do in the package. */
const writeVitestConfig = (target) => {
  const path = join(root, OUTPUT, 'vitest', `${target.name}.config.mts`)
  mkdirSync(dirname(path), { recursive: true })
  writeFileSync(path, renderVitestConfig(target.at))
  return relative(root, path)
}

/** The workspace CLI reads target paths relative to the repository root. */
export const createStrykerCommand = () => ({
  command: 'node',
  args: [
    join(import.meta.dirname, 'node_modules/@stryker-mutator/core/bin/stryker.js'),
    'run',
    join(import.meta.dirname, 'stryker.config.mjs'),
  ],
  cwd: root,
})

const runTs = (target, [index, count], { report, cache }, file) => {
  const sources = file
    ? [file]
    : selectShardItems(
        listSources(target),
        getShardOwners(target, count),
        index,
        count,
        countLines,
      )
  const mutate = sources
  if (mutate.length === 0) return null
  const settings = {
    target,
    vitestConfig: writeVitestConfig(target),
    mutate,
    concurrency: getWorkers(),
    report: relative(root, report),
    html: relative(root, report.replace(/\.json$/, '.html')),
    incrementalFile: file ? null : relative(root, cache),
  }
  const { command, args, cwd } = createStrykerCommand()
  const status = run(command, args, {
    cwd,
    env: { ...process.env, NUMEN_MUTATION: JSON.stringify(settings) },
  })
  // Stryker reports every file its incremental file holds; the shard reports the files it mutated.
  if (existsSync(report)) {
    writeFileSync(
      report,
      JSON.stringify(keepFiles(JSON.parse(readFileSync(report, 'utf8')), mutate)),
    )
  }
  return status
}

/* ---------------------------------- Main ---------------------------------- */

/** The mutants its tests did not notice, one line each, by file and line. */
export const formatSurvivors = (mutants) =>
  mutants
    .filter((one) => one.status === 'Survived' || one.status === 'NoCoverage')
    .sort((a, b) => a.path.localeCompare(b.path) || a.line - b.line)
    .map(
      (one) =>
        `${one.path}:${one.line} ${one.status === 'NoCoverage' ? 'not covered' : 'survived'} ${one.mutator}: ${one.original} → ${one.replacement}`,
    )

/** Reads the Go shard weights before a fresh run discards the previous results. */
export const prepareCache = (target, path, isFresh) => {
  const hasCache = existsSync(path)
  const costs =
    target.kind === 'go' && hasCache
      ? readGoCosts(JSON.parse(readFileSync(path, 'utf8')))
      : new Map()
  if (isFresh && hasCache) rmSync(path)
  const action = !hasCache ? 'absent' : isFresh ? 'deleted' : 'retained'
  console.log(`${target.name}: fresh=${isFresh}, mutation cache ${action}`)
  return costs
}

const main = () => {
  const { target, shard, file, packages } = parseArgs(process.argv.slice(2))
  const name = file ? `file-${file.replaceAll('/', '-')}` : getRunName(target, shard)
  mkdirSync(join(root, OUTPUT, 'reports'), { recursive: true })
  mkdirSync(join(root, OUTPUT, 'cache'), { recursive: true })
  const report = join(root, OUTPUT, 'reports', `${name}.json`)
  const paths = {
    report,
    cache: join(root, OUTPUT, 'cache', getCacheFile(target)),
    result: join(root, OUTPUT, 'cache', `${name}.result.json`),
    runPaths: join(root, OUTPUT, 'cache', getRunPathsFile(name)),
  }
  rmSync(report, { force: true })
  const costs = prepareCache(target, paths.cache, process.env.NUMEN_MUTATION_FRESH === 'true')
  const status =
    target.kind === 'go'
      ? runGo(target, shard, paths, file, packages, costs)
      : runTs(target, shard, paths, file)
  if (status === null) {
    console.log(`${name}: nothing to mutate`)
    writeFileSync(report, JSON.stringify({ schemaVersion: '2', thresholds: {}, files: {} }))
    return
  }
  // No threshold is passed to either tool, so a non-zero exit is a run that could not answer.
  if (status !== 0) {
    console.error(`${name}: the run failed with status ${status}`)
    process.exit(1)
  }
  if (file) {
    const lines = formatSurvivors(readMutants(target, [JSON.parse(readFileSync(report, 'utf8'))]))
    console.log(`\n${lines.length} mutants of ${file} not noticed by its tests`)
    for (const line of lines) console.log(line)
  }
}

if (process.argv[1] === new URL(import.meta.url).pathname) main()
