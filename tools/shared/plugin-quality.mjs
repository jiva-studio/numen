/**
 * Plugin quality files: the mutation score of `.github/workflows/mutation.yml` and the statement
 * coverage of `.github/workflows/coverage.yml`, one entry per measured target.
 *
 * An aggregated index is `{ "measuredAt": "<ISO time>", "targets": [{ "target",
 * "mutationScore" | "coverage", "measuredAt" }] }`, ordered by target. A per-plugin quality file is
 * `{ "pluginId": "<id>", "measuredAt": "<ISO time>", "mutation"?: ..., "coverage"?: ... }`. A
 * target is named as `tools/ci-mutation/targets.mjs` names it: `plugins-<folder>`, with `-go` or
 * `-ts` where the folder holds both.
 */
import { existsSync, readFileSync, readdirSync } from 'node:fs'
import { join } from 'node:path'

/** The storage paths of the aggregated quality indexes, under the downloads zone. */
export const QUALITY_FILES = {
  mutation: 'plugins/registry/mutation.json',
  coverage: 'plugins/registry/coverage.json',
}

/** The legacy storage paths checked when the registry paths are absent. */
export const LEGACY_QUALITY_FILES = {
  mutation: 'plugins/quality/mutation.json',
  coverage: 'plugins/quality/coverage.json',
}

const TARGET_PREFIX = 'plugins-'
const KIND_SUFFIXES = ['', '-go', '-ts']
const QUALITY_KINDS = ['mutation', 'coverage']

/** The storage path of a plugin's quality file, under the downloads zone. */
export const getPluginQualityPath = (pluginId) => `plugins/catalog/${pluginId}/quality.json`

/** Whether a target is a plugin folder. */
export const isPluginTarget = (name) => name.startsWith(TARGET_PREFIX)

/** The target names a plugin folder can be measured under, with the kind each one names. */
export const listPluginTargets = (folder) =>
  KIND_SUFFIXES.map((suffix) => ({
    target: `${TARGET_PREFIX}${folder}${suffix}`,
    kind: suffix === '' ? null : suffix.slice(1),
  }))

/**
 * Maps each plugin folder under `pluginsDir` to the `id` in its `manifest.json`.
 *
 * @param {string} pluginsDir
 * @returns {Map<string, string>}
 */
export const readPluginIdsByFolder = (pluginsDir) => {
  const ids = new Map()
  if (!existsSync(pluginsDir)) return ids
  for (const entry of readdirSync(pluginsDir, { withFileTypes: true })) {
    if (!entry.isDirectory()) continue
    const manifestPath = join(pluginsDir, entry.name, 'manifest.json')
    if (!existsSync(manifestPath)) continue
    const manifest = JSON.parse(readFileSync(manifestPath, 'utf8'))
    if (typeof manifest?.id === 'string' && manifest.id.length > 0) {
      ids.set(entry.name, manifest.id)
    }
  }
  return ids
}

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
 * Groups target entries by plugin id, ordered by plugin id.
 *
 * @param {{ target: string }[]} entries
 * @param {Map<string, string>} idsByFolder
 * @returns {Map<string, { target: string }[]>}
 */
export const groupEntriesByPlugin = (entries, idsByFolder) => {
  const grouped = new Map()
  for (const entry of entries) {
    const resolved = resolvePluginTarget(entry.target, idsByFolder)
    if (!resolved) continue
    const list = grouped.get(resolved.pluginId) ?? []
    list.push(entry)
    grouped.set(resolved.pluginId, list)
  }
  return new Map([...grouped.entries()].sort(([a], [b]) => a.localeCompare(b)))
}

/** A value rounded to one decimal place. */
export const roundScore = (value) => Math.round(value * 10) / 10

/**
 * The entries of `previous` with `entries` laid over them by target: a target measured now takes
 * its new entry, a target not measured now keeps the one it had.
 *
 * @param {{ targets?: object[] } | null} previous - the file as stored, or null
 * @param {{ target: string }[]} entries - the entries measured now
 * @param {string} measuredAt - the time of this measurement
 * @returns {{ measuredAt: string, targets: object[] }} the file to store
 */
export const mergeQualityFile = (previous, entries, measuredAt) => {
  const byTarget = new Map((previous?.targets ?? []).map((one) => [one.target, one]))
  for (const entry of entries) byTarget.set(entry.target, entry)
  return {
    measuredAt,
    targets: [...byTarget.values()].sort((a, b) => a.target.localeCompare(b.target)),
  }
}

/**
 * Merges `entries` of `kind` (`mutation` or `coverage`) into a plugin's quality document,
 * preserving stored measurements of the other kind.
 *
 * @param {string} pluginId
 * @param {'mutation' | 'coverage'} kind
 * @param {{ mutation?: { measuredAt?: string, targets?: object[] }, coverage?: { measuredAt?: string, targets?: object[] } } | null} previous
 * @param {{ target: string }[]} entries
 * @param {string} measuredAt
 * @returns {{ pluginId: string, measuredAt: string, mutation?: object, coverage?: object }}
 */
export const mergePluginQualityFile = (pluginId, kind, previous, entries, measuredAt) => {
  const next = { pluginId, measuredAt }
  for (const current of QUALITY_KINDS) {
    if (current === kind) {
      next[current] = mergeQualityFile(previous?.[current] ?? null, entries, measuredAt)
    } else if (previous?.[current]) {
      next[current] = previous[current]
    }
  }
  const latest = QUALITY_KINDS.map((current) => next[current]?.measuredAt)
    .filter(Boolean)
    .sort()
    .at(-1)
  next.measuredAt = latest ?? measuredAt
  return next
}

/** The text a quality file holds. */
export const formatQualityFile = (file) => `${JSON.stringify(file, null, 2)}\n`
