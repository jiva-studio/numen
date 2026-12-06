#!/usr/bin/env node
/**
 * Writes the quality folder the collector reads (`--quality`) and per-plugin quality files
 * (`<out>/catalog/<plugin-id>/quality.json`) from the artifacts of workflow runs:
 *
 *   gh run download <mutation run> --pattern 'mutation-*' --dir <reports>
 *   gh run download <coverage run> --name plugin-quality-coverage --dir <coverage>
 *   node tools/plugin-registry/quality-from-run.mjs --out <dir> [--mutation <reports>] [--coverage <coverage>]
 *
 * `--mutation` is a folder of shard reports, at any depth; `--coverage` is the folder or the file
 * `coverage.json` that `tools/ci-coverage/collect.mjs --quality` writes.
 */
import { copyFileSync, existsSync, mkdirSync, readFileSync, statSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'
import { listMutationScores } from '../ci-mutation/quality.mjs'
import { getTargets } from '../ci-mutation/targets.mjs'
import {
  formatQualityFile,
  groupEntriesByPlugin,
  mergePluginQualityFile,
  mergeQualityFile,
  readPluginIdsByFolder,
} from '../shared/plugin-quality.mjs'

const PLUGINS_DIR = fileURLToPath(new URL('../../plugins/', import.meta.url))

const readOption = (args, name) => (args.includes(name) ? args[args.indexOf(name) + 1] : null)

/**
 * Writes aggregated `mutation.json` / `coverage.json` into `out` and per-plugin quality files into
 * `<out>/catalog/<plugin-id>/quality.json`.
 *
 * @param {object} options
 * @param {string} options.out
 * @param {string | null} [options.mutationDir]
 * @param {string | null} [options.coveragePath]
 * @param {string} [options.pluginsDir]
 * @param {{ name: string, shards: number }[]} [options.targets]
 * @param {string} [options.measuredAt]
 */
export const writeQualityFromRun = ({
  out,
  mutationDir = null,
  coveragePath = null,
  pluginsDir = PLUGINS_DIR,
  targets = null,
  measuredAt = new Date().toISOString(),
}) => {
  mkdirSync(out, { recursive: true })
  const byKind = {}
  let mutationCount = 0
  let coverageFile = null

  if (mutationDir) {
    const resolvedTargets = targets ?? getTargets()
    const entries = listMutationScores(resolvedTargets, mutationDir, measuredAt)
    const file = mergeQualityFile(null, entries, measuredAt)
    writeFileSync(join(out, 'mutation.json'), formatQualityFile(file))
    byKind.mutation = file
    mutationCount = entries.length
  }

  if (coveragePath) {
    coverageFile = statSync(coveragePath).isDirectory()
      ? join(coveragePath, 'coverage.json')
      : coveragePath
    if (!existsSync(coverageFile)) throw new Error(`${coverageFile} does not exist`)
    copyFileSync(coverageFile, join(out, 'coverage.json'))
    byKind.coverage = JSON.parse(readFileSync(coverageFile, 'utf8'))
  }

  const idsByFolder = readPluginIdsByFolder(pluginsDir)
  const pluginDocs = new Map()
  for (const [kind, file] of Object.entries(byKind)) {
    const grouped = groupEntriesByPlugin(file.targets ?? [], idsByFolder)
    for (const [pluginId, entries] of grouped) {
      const previous = pluginDocs.get(pluginId) ?? null
      pluginDocs.set(
        pluginId,
        mergePluginQualityFile(pluginId, kind, previous, entries, file.measuredAt ?? measuredAt),
      )
    }
  }

  const pluginIds = [...pluginDocs.keys()].sort((a, b) => a.localeCompare(b))
  for (const pluginId of pluginIds) {
    const pluginDir = join(out, 'catalog', pluginId)
    mkdirSync(pluginDir, { recursive: true })
    writeFileSync(join(pluginDir, 'quality.json'), formatQualityFile(pluginDocs.get(pluginId)))
  }

  return { mutationCount, coverageFile, pluginIds }
}

const main = () => {
  const args = process.argv.slice(2)
  const out = readOption(args, '--out')
  if (!out)
    throw new Error(
      'usage: quality-from-run.mjs --out <dir> [--mutation <dir>] [--coverage <dir|file>]',
    )
  const { mutationCount, coverageFile, pluginIds } = writeQualityFromRun({
    out,
    mutationDir: readOption(args, '--mutation'),
    coveragePath: readOption(args, '--coverage'),
  })
  if (readOption(args, '--mutation')) console.log(`${mutationCount} plugin mutation scores`)
  if (coverageFile) console.log(`coverage from ${coverageFile}`)
  if (pluginIds.length > 0) console.log(`${pluginIds.length} per-plugin quality files`)
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  try {
    main()
  } catch (error) {
    console.error(error.message)
    process.exit(1)
  }
}
