/**
 * Plugin quality files: one `quality.json` per plugin, internal or external, in the same format.
 *
 *   {
 *     "pluginId": "<id>",
 *     "measuredAt": "<ISO time>",
 *     "targets": [{ "kind": "go" | "ts" | null, "mutationScore": <percent> | null,
 *                   "coverage": <percent> | null, "measuredAt": "<ISO time>" | null }],
 *     "tests": { "go": <count>, "typescript": <count>, "stories": <count> }
 *   }
 *
 * A target is the Go code (`go`), the TypeScript code (`ts`) or the whole plugin (`null`); `tests`
 * is optional. The plugins of this repository get theirs from `.github/workflows/mutation.yml` and
 * `.github/workflows/coverage.yml`, whose measurements are
 * `{ "measuredAt": "<ISO time>", "targets": [{ "target", "mutationScore" | "coverage", "measuredAt" }] }`
 * with each target named as `tools/ci-mutation/targets.mjs` names it: `plugins-<folder>`, with `-go`
 * or `-ts` where the folder holds both.
 */

const TARGET_PREFIX = 'plugins-'
const KIND_SUFFIXES = ['', '-go', '-ts']
const TARGET_KINDS = [null, 'go', 'ts']
const MEASURE_FIELDS = { mutation: 'mutationScore', coverage: 'coverage' }

/** The measurements merged into a plugin quality file. */
export const QUALITY_KINDS = Object.keys(MEASURE_FIELDS)

/** The path of a plugin's quality file, under `plugins/` of the downloads zone. */
export const getPluginQualityFile = (pluginId) => `catalog/${pluginId}/quality.json`

/** The storage path of a plugin's quality file, under the downloads zone. */
export const getPluginQualityPath = (pluginId) => `plugins/${getPluginQualityFile(pluginId)}`

/** Whether a target is a plugin folder. */
export const isPluginTarget = (name) => name.startsWith(TARGET_PREFIX)

/**
 * Resolves a plugin target name to its plugin id, folder, and kind using `idsByFolder`.
 *
 * @param {string} target
 * @param {Map<string, string>} idsByFolder
 * @returns {{ pluginId: string, folder: string, kind: string | null } | null}
 */
export const resolvePluginTarget = (target, idsByFolder) => {
  if (!isPluginTarget(target)) return null
  const rest = target.slice(TARGET_PREFIX.length)
  if (idsByFolder.has(rest)) {
    return { pluginId: idsByFolder.get(rest), folder: rest, kind: null }
  }
  for (const suffix of KIND_SUFFIXES) {
    if (!suffix || !rest.endsWith(suffix)) continue
    const folder = rest.slice(0, -suffix.length)
    if (idsByFolder.has(folder)) {
      return { pluginId: idsByFolder.get(folder), folder, kind: suffix.slice(1) }
    }
  }
  return null
}

/**
 * Groups measured entries by plugin id, ordered by plugin id, each with the kind its target names.
 *
 * @param {{ target: string }[]} entries
 * @param {Map<string, string>} idsByFolder
 * @returns {Map<string, { target: string, kind: string | null }[]>}
 */
export const groupEntriesByPlugin = (entries, idsByFolder) => {
  const grouped = new Map()
  for (const entry of entries) {
    const resolved = resolvePluginTarget(entry.target, idsByFolder)
    if (!resolved) continue
    const list = grouped.get(resolved.pluginId) ?? []
    list.push({ ...entry, kind: resolved.kind })
    grouped.set(resolved.pluginId, list)
  }
  return new Map([...grouped.entries()].sort(([a], [b]) => a.localeCompare(b)))
}

/** A value rounded to one decimal place. */
export const roundScore = (value) => Math.round(value * 10) / 10

/** A measurement of `entries`, ordered by target. */
export const createMeasurement = (entries, measuredAt) => ({
  measuredAt,
  targets: [...entries].sort((a, b) => a.target.localeCompare(b.target)),
})

const isObject = (value) => typeof value === 'object' && value !== null && !Array.isArray(value)

const readPercent = (value) =>
  typeof value === 'number' && Number.isFinite(value) && value >= 0 && value <= 100 ? value : null

const readCount = (value) => (Number.isSafeInteger(value) && value >= 0 ? value : 0)

const readTime = (value) =>
  typeof value === 'string' && !Number.isNaN(Date.parse(value)) ? value : null

const getLatest = (times) => times.filter(Boolean).sort().at(-1) ?? null

/** The test counts of `tests`, each a non-negative integer or 0. */
export const readTests = (tests) => ({
  go: readCount(tests?.go),
  typescript: readCount(tests?.typescript),
  stories: readCount(tests?.stories),
})

/** Whether `tests` counts at least one test. */
export const hasTests = (tests) => tests.go + tests.typescript + tests.stories > 0

const readTarget = (value) => {
  if (!isObject(value)) return null
  const kind = value.kind ?? null
  if (!TARGET_KINDS.includes(kind)) return null
  const mutationScore = readPercent(value.mutationScore)
  const coverage = readPercent(value.coverage)
  if (mutationScore === null && coverage === null) return null
  return { kind, mutationScore, coverage, measuredAt: readTime(value.measuredAt) }
}

const sortTargets = (targets) =>
  [...targets].sort((a, b) => TARGET_KINDS.indexOf(a.kind) - TARGET_KINDS.indexOf(b.kind))

const createQualityFile = (pluginId, measuredAt, targets, tests) => ({
  pluginId,
  measuredAt: measuredAt ?? getLatest(targets.map((one) => one.measuredAt)),
  targets: sortTargets(targets),
  ...(tests ? { tests } : {}),
})

/**
 * The quality file `document` of the plugin `pluginId`, keeping only what the format allows: a
 * target with an unknown kind, a duplicate kind, or no percentage is left out, a count that is not
 * a non-negative integer is 0. Null when `document` is not an object, names another plugin, or
 * holds no target and no test.
 *
 * @param {unknown} document
 * @param {string} pluginId
 */
export const readQualityFile = (document, pluginId) => {
  if (!isObject(document) || document.pluginId !== pluginId) return null
  const byKind = new Map()
  for (const value of Array.isArray(document.targets) ? document.targets : []) {
    const target = readTarget(value)
    if (target && !byKind.has(target.kind)) byKind.set(target.kind, target)
  }
  const tests = isObject(document.tests) ? readTests(document.tests) : null
  if (byKind.size === 0 && !(tests && hasTests(tests))) return null
  return createQualityFile(pluginId, readTime(document.measuredAt), [...byKind.values()], tests)
}

/**
 * The quality file of `pluginId` with `entries` of `kind` (`mutation` or `coverage`) laid over
 * `previous`: a target measured now takes the new number and keeps the other one, a target not
 * measured now keeps what it had.
 *
 * @param {string} pluginId
 * @param {'mutation' | 'coverage'} kind
 * @param {unknown} previous - the file as stored, or null
 * @param {{ kind: string | null, measuredAt?: string }[]} entries - the entries measured now
 * @param {string} measuredAt - the time of this measurement
 */
export const mergePluginQualityFile = (pluginId, kind, previous, entries, measuredAt) => {
  const field = MEASURE_FIELDS[kind]
  if (!field) throw new Error(`no quality kind called ${kind}`)
  const storedFile = readQualityFile(previous, pluginId)
  const byKind = new Map((storedFile?.targets ?? []).map((one) => [one.kind, one]))
  for (const entry of entries) {
    const target = byKind.get(entry.kind) ?? {
      kind: entry.kind,
      mutationScore: null,
      coverage: null,
      measuredAt: null,
    }
    byKind.set(entry.kind, {
      ...target,
      [field]: entry[field],
      measuredAt: getLatest([target.measuredAt, entry.measuredAt ?? measuredAt]),
    })
  }
  const targets = [...byKind.values()]
  return createQualityFile(
    pluginId,
    getLatest([storedFile?.measuredAt, ...targets.map((one) => one.measuredAt)]),
    targets,
    storedFile?.tests ?? null,
  )
}

/** The text a quality file holds. */
export const formatQualityFile = (file) => `${JSON.stringify(file, null, 2)}\n`
