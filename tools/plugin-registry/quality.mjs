/**
 * The quality of a plugin as the registry shows it. A plugin of this repository takes the numbers
 * of the nightly mutation and coverage workflows from its own quality file
 * (`tools/shared/plugin-quality.mjs`) and the tests counted in its folder; a plugin of another
 * repository takes the `quality.json` its author publishes.
 */
import { existsSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import { getPluginQualityFile, listPluginTargets } from '../shared/plugin-quality.mjs'

const readFromFolder = (dir, pluginId) => {
  const file = join(dir, getPluginQualityFile(pluginId))
  return existsSync(file) ? JSON.parse(readFileSync(file, 'utf8')) : null
}

const readFromUrl = async (base, pluginId, fetcher) => {
  const path = getPluginQualityFile(pluginId)
  const response = await fetcher(`${base.replace(/\/+$/, '')}/${path}`)
  if (response.status === 404) return null
  if (!response.ok) throw new Error(`${path} was answered with ${response.status}`)
  return response.json()
}

/**
 * The reader of each plugin's quality file at `source`, a folder or an https URL holding
 * `catalog/<plugin-id>/quality.json` as the downloads zone holds it under `plugins/`. A missing
 * file, and every file without a source, is null.
 *
 * @param {string | null} source
 * @param {typeof fetch} fetcher
 * @returns {(pluginId: string) => Promise<object | null>}
 */
export const createQualityReader =
  (source, fetcher = fetch) =>
  async (pluginId) => {
    if (source?.startsWith('https://')) return readFromUrl(source, pluginId, fetcher)
    if (source) return readFromFolder(source, pluginId)
    return null
  }

const getLatest = (...dates) => dates.filter(Boolean).sort().at(-1) ?? null

const hasTests = (tests) => tests.go + tests.typescript + tests.stories > 0

const mapByTarget = (file) => new Map((file?.targets ?? []).map((one) => [one.target, one]))

/**
 * The quality of the plugin folder `folder`: one entry per target its quality file measured and
 * the counts of its tests; null when nothing was measured and it holds no tests.
 *
 * @param {string} folder
 * @param {{ mutation?: { targets?: object[] }, coverage?: { targets?: object[] } } | null} document
 *   - the plugin's quality file
 * @param {{ go: number, typescript: number, stories: number }} tests
 */
export const getInternalQuality = (folder, document, tests) => {
  const files = {
    mutation: mapByTarget(document?.mutation),
    coverage: mapByTarget(document?.coverage),
  }
  const entries = listPluginTargets(folder).flatMap(({ target, kind }) => {
    const mutation = files.mutation.get(target)
    const coverage = files.coverage.get(target)
    if (!mutation && !coverage) return []
    return [
      {
        target,
        kind,
        mutationScore: mutation?.mutationScore ?? null,
        coverage: coverage?.coverage ?? null,
        measuredAt: getLatest(mutation?.measuredAt, coverage?.measuredAt),
      },
    ]
  })
  return entries.length === 0 && !hasTests(tests) ? null : { reportedBy: 'numen', entries, tests }
}

const readPercent = (value) =>
  typeof value === 'number' && Number.isFinite(value) && value >= 0 && value <= 100 ? value : null

const readCount = (value) => (Number.isSafeInteger(value) && value >= 0 ? value : 0)

const readTests = (tests) => ({
  go: readCount(tests?.go),
  typescript: readCount(tests?.typescript),
  stories: readCount(tests?.stories),
})

/**
 * The quality an author reports in `quality.json`; null when the file is absent or names no
 * percentage and no test count.
 */
export const getExternalQuality = (document) => {
  if (document === null || typeof document !== 'object') return null
  const mutationScore = readPercent(document.mutationScore)
  const coverage = readPercent(document.coverage)
  const tests = readTests(document.tests)
  const isMeasured = mutationScore !== null || coverage !== null
  if (!isMeasured && !hasTests(tests)) return null
  const measuredAt = typeof document.measuredAt === 'string' ? document.measuredAt : null
  return {
    reportedBy: 'author',
    entries: isMeasured ? [{ target: null, kind: null, mutationScore, coverage, measuredAt }] : [],
    tests,
  }
}
