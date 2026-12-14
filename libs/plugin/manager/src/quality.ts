/** What the Quality tab of a plugin page shows, read from the report the registry publishes. */
import type { PluginProvenance } from './plugins'
import type { PluginCheck, PluginQuality, PluginQualityTarget, PluginReport } from './report'
import { PLUGIN_WORDS as words } from './words'

/** One row of the table of tests: what it measures and its value for Go and for TypeScript, blank where none. */
export interface PluginTestRow {
  readonly name: string
  readonly go: string
  readonly typescript: string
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

/**
 * Whether the Vulnerabilities island has something true to say: known vulnerabilities to list, or a
 * vulnerability scan that passed. A scan that was skipped or failed with no list says nothing.
 */
export const hasVulnerabilityResult = (report: PluginReport): boolean =>
  report.dependencies !== null &&
  (report.dependencies.vulnerabilities.length > 0 ||
    report.checks.some((one) => one.id === 'vulnerabilities' && one.status === 'pass'))

/** The summary of the checks: how many passed, how many warn and, where any did, how many failed. */
export const getCheckSummary = (checks: readonly PluginCheck[]): string => {
  const count = (status: PluginCheck['status']): number =>
    checks.filter((one) => one.status === status).length
  return words.checkSummary(count('pass'), count('warn'), count('fail'))
}

const formatPercent = (value: number | null | undefined): string =>
  value === null || value === undefined ? '' : `${Math.round(value * 10) / 10}%`

const formatCount = (count: number): string => (count > 0 ? String(count) : '')

const findTarget = (quality: PluginQuality, kind: 'go' | 'ts'): PluginQualityTarget | undefined => {
  const own = quality.targets.find((one) => one.kind === kind)
  if (own) return own
  const isTypeScriptOnly = quality.typescriptTests > 0 && quality.goTests === 0
  return (kind === 'ts') === isTypeScriptOnly
    ? quality.targets.find((one) => one.kind === 'all')
    : undefined
}

/**
 * The rows of the table of tests: the tests, the mutation score, the coverage and the stories. A
 * plugin measured as a whole has its measures under TypeScript where it has TypeScript tests and no
 * Go tests, and under Go otherwise.
 */
export const getTestRows = (quality: PluginQuality): readonly PluginTestRow[] => {
  const go = findTarget(quality, 'go')
  const typescript = findTarget(quality, 'ts')
  return [
    {
      name: words.testRows.tests,
      go: formatCount(quality.goTests),
      typescript: formatCount(quality.typescriptTests),
    },
    {
      name: words.testRows.mutationScore,
      go: formatPercent(go?.mutationScore),
      typescript: formatPercent(typescript?.mutationScore),
    },
    {
      name: words.testRows.coverage,
      go: formatPercent(go?.coverage),
      typescript: formatPercent(typescript?.coverage),
    },
    { name: words.testRows.stories, go: '', typescript: formatCount(quality.stories) },
  ]
}

/** The name of a check the registry runs; a check this window does not know is its id. */
export const getCheckName = (id: string): string =>
  new Map<string, string>(Object.entries(words.checkNames)).get(id) ?? id
