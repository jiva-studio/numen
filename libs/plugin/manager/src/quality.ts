/** What the Quality tab of a plugin page shows, read from the report the registry publishes. */
import { getLanguage } from '@numen/ui'
import type { PluginProvenance } from './plugins'
import type { PluginCheck, PluginDependency, PluginQuality, PluginReport } from './report'
import { t } from './t'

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

const formatPercent = (value: number | null | undefined): string =>
  value === null || value === undefined
    ? ''
    : `${new Intl.NumberFormat(getLanguage()).format(Math.round(value * 10) / 10)}%`

const formatCount = (count: number): string => (count > 0 ? String(count) : '')

/**
 * The rows of the tests of a plugin: all its tests, the mutation score and the coverage of the plugin
 * as a whole, and its stories.
 */
export const getTestRows = (quality: PluginQuality): readonly PluginTestRow[] => {
  const whole = quality.targets.find((one) => one.kind === 'all')
  return [
    { name: t('tests.count'), value: formatCount(quality.goTests + quality.typescriptTests) },
    { name: t('tests.mutationScore'), value: formatPercent(whole?.mutationScore) },
    { name: t('tests.coverage'), value: formatPercent(whole?.coverage) },
    { name: t('tests.stories'), value: formatCount(quality.stories) },
  ]
}

const ECOSYSTEMS: Readonly<Record<string, string>> = { go: 'Go', npm: 'npm' }

/** The note under a dependency: its ecosystem, its version and its license. */
export const getDependencyNote = (dependency: PluginDependency): string =>
  [
    ECOSYSTEMS[dependency.ecosystem] ?? dependency.ecosystem,
    dependency.version,
    dependency.license || t('dependencies.licenseUnknown'),
  ].join(' · ')

const CHECKS = [
  'manifest',
  'license',
  'readme',
  'screenshots',
  'permissions',
  'artifacts',
  'attestation',
  'audit',
  'vulnerabilities',
  'tests',
  'mutation',
  'stories',
  'manual',
  'network',
] as const

/** The name of a check the registry runs; a check this window does not know is its id. */
export const getCheckName = (id: string): string => {
  const check = CHECKS.find((one) => one === id)
  return check === undefined ? id : t(`checks.name.${check}`)
}
