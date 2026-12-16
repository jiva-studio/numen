import type { CatalogFailure, CatalogReport } from '@numen/core-client'
import { asValue, type Result } from '@numen/result'
import type {
  PluginCheck,
  PluginCheckStatus,
  PluginDependencies,
  PluginQuality,
  PluginQualityKind,
  PluginReport,
} from '@numen/plugin-manager'
import type { WindowClients } from '@/shared/api/clients'

type WireQuality = NonNullable<CatalogReport['quality']>

type WireDependencies = NonNullable<CatalogReport['dependencies']>

const CHECK_STATUSES: ReadonlySet<string> = new Set<PluginCheckStatus>([
  'pass',
  'warn',
  'fail',
  'info',
  'skipped',
])

const isCheckStatus = (value: string): value is PluginCheckStatus => CHECK_STATUSES.has(value)

const getQualityKind = (kind: string): PluginQualityKind | null => {
  if (kind === 'go' || kind === 'ts') return kind
  return kind === '' ? 'all' : null
}

const createQuality = (quality: WireQuality): PluginQuality => ({
  isReportedByAuthor: quality.isReportedByAuthor,
  targets: quality.targets.flatMap((target) => {
    const kind = getQualityKind(target.kind)
    return kind === null
      ? []
      : [{ kind, mutationScore: target.mutationScore ?? null, coverage: target.coverage ?? null }]
  }),
  goTests: quality.goTests,
  typescriptTests: quality.typescriptTests,
  stories: quality.stories,
})

const createDependencies = (dependencies: WireDependencies): PluginDependencies => ({
  packages: dependencies.packages.map((one) => ({
    ecosystem: one.ecosystem,
    name: one.name,
    version: one.version,
    license: one.license,
  })),
  indirectGo: dependencies.indirectGo,
  indirectNpm: dependencies.indirectNpm,
  vulnerabilities: dependencies.vulnerabilities.map((one) => ({
    id: one.id,
    url: one.url,
    summary: one.summary,
    ecosystem: one.ecosystem,
    name: one.name,
    version: one.version,
  })),
})

const createReport = (report: CatalogReport): PluginReport => ({
  releases: report.releases.map((one) => ({
    version: one.version,
    date: one.date,
    changes: one.changes,
    notes: one.notes,
  })),
  checks: report.checks.flatMap((one): PluginCheck[] =>
    isCheckStatus(one.status) ? [{ id: one.id, status: one.status, detail: one.detail }] : [],
  ),
  quality: report.quality ? createQuality(report.quality) : null,
  dependencies: report.dependencies ? createDependencies(report.dependencies) : null,
  downloads: report.downloads.map((one) => ({
    id: one.id,
    kind: one.kind,
    version: one.version,
    platforms: one.platforms.map((file) => ({
      platform: file.platform,
      size: file.size === undefined ? null : Number(file.size),
      sha256: file.sha256,
    })),
  })),
  artifacts: report.artifacts.map((one) => ({
    name: one.name,
    platform: one.platform,
    arch: one.arch,
    size: Number(one.size),
    sha256: one.sha256,
    url: one.url,
  })),
})

/**
 * The report the public registry publishes of a plugin over `pluginCatalog`. A check of a result or
 * a measure of a language this window does not know is left out. Where the core cannot answer, the
 * failure is returned.
 */
export const createReportReader =
  (pluginCatalog: WindowClients['pluginCatalog']) =>
  async (pluginId: string): Promise<ReportAnswer> => {
    const answer = await pluginCatalog.getReport(pluginId)
    return answer.ok ? asValue(createReport(answer.value)) : answer
  }

/** The report of a plugin, or why the core gave none. */
export type ReportAnswer = Result<PluginReport, CatalogFailure>

export type ReportReader = ReturnType<typeof createReportReader>
