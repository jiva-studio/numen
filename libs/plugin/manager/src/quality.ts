/** What the Quality tab of a plugin page shows, read from the report the registry publishes. */
import type { PluginProvenance } from './plugins'
import type { PluginCheck, PluginQuality, PluginReport } from './report'
import { PLUGIN_WORDS as words } from './words'

/** One row of the tests of a plugin: what it measures and its value, blank where the registry has none. */
export interface PluginTestRow {
  readonly name: string
  readonly value: string
}

/** Whether the registry publishes checks, quality or dependencies of the plugin. */
export const hasQualityReport = (report: PluginReport | null | undefined): boolean =>
  !!report && (report.checks.length > 0 || report.quality !== null || report.dependencies !== null)

/**
 * The provenance to show on a check row: only on the build provenance check that passed, and only
 * where the provenance names a commit.
 */
export const getBuildProvenance = (
  check: PluginCheck,
  provenance: PluginProvenance | null | undefined,
): PluginProvenance | null =>
  check.id === 'attestation' && check.status === 'pass' && provenance?.commit ? provenance : null

/** The summary of the checks: how many passed, how many warn and, where any did, how many failed. */
export const getCheckSummary = (checks: readonly PluginCheck[]): string => {
  const count = (status: PluginCheck['status']): number =>
    checks.filter((one) => one.status === status).length
  return words.checkSummary(count('pass'), count('warn'), count('fail'))
}

const formatPercent = (value: number | null | undefined): string =>
  value === null || value === undefined ? '' : `${Math.round(value * 10) / 10}%`

const formatCount = (count: number): string => (count > 0 ? String(count) : '')

/**
 * The rows of the tests of a plugin: all its tests, the mutation score and the coverage of the plugin
 * as a whole, and its stories.
 */
export const getTestRows = (quality: PluginQuality): readonly PluginTestRow[] => {
  const whole = quality.targets.find((one) => one.kind === 'all')
  return [
    { name: words.testRows.tests, value: formatCount(quality.goTests + quality.typescriptTests) },
    { name: words.testRows.mutationScore, value: formatPercent(whole?.mutationScore) },
    { name: words.testRows.coverage, value: formatPercent(whole?.coverage) },
    { name: words.testRows.stories, value: formatCount(quality.stories) },
  ]
}

/** The name of a check the registry runs; a check this window does not know is its id. */
export const getCheckName = (id: string): string =>
  new Map<string, string>(Object.entries(words.checkNames)).get(id) ?? id
