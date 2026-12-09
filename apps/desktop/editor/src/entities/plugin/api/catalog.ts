/**
 * The plugin catalog: the plugins the application has and the ones it could have.
 */
import { CATALOG_STATE, type CatalogEntry as CatalogEntryMessage } from '@numen/core-client'
import type { WindowClients } from '@/shared/api/clients'
import type { Result } from '@numen/result'
import type { CatalogEntry, CatalogListing } from '../lib/catalogEntry'

type AuditStatus = NonNullable<CatalogEntry['auditStatus']>

const isAuditStatus = (value: string): value is AuditStatus =>
  value === 'pass' || value === 'warn' || value === 'fail'

type CatalogAudit = NonNullable<CatalogEntry['audits']>[number]
type AuditSeverity = CatalogAudit['findings'][number]['severity']

const getAuditSeverity = (value: string): AuditSeverity =>
  value === 'critical' || value === 'warning' ? value : 'info'

const getAudits = (entry: CatalogEntryMessage): readonly CatalogAudit[] =>
  entry.audits.flatMap((audit) =>
    isAuditStatus(audit.status)
      ? [
          {
            version: audit.version,
            commit: audit.commit,
            auditedAt: audit.auditedAt,
            status: audit.status,
            reviewer: audit.reviewer,
            summary: audit.summary,
            charsRead: Number(audit.charsRead),
            charsTotal: Number(audit.charsTotal),
            findings: audit.findings.map((finding) => ({
              severity: getAuditSeverity(finding.severity),
              rule: finding.rule,
              file: finding.file,
              line: finding.line > 0 ? finding.line : null,
              message: finding.message,
              explanation: finding.explanation,
            })),
          },
        ]
      : [],
  )

interface RevocationMessage {
  readonly id: string
  readonly version: string
  readonly reason: string
}

const getProvenance = (
  entry: CatalogEntryMessage,
): NonNullable<CatalogEntry['provenance']> | null =>
  entry.provenance?.commitUrl
    ? {
        commit: entry.provenance.commit,
        commitUrl: entry.provenance.commitUrl,
        runUrl: entry.provenance.runUrl || null,
      }
    : null

const getCategory = (entry: CatalogEntryMessage): string =>
  entry.contributes?.category || entry.category || ''

const createEntry = (
  entry: CatalogEntryMessage,
  revocations: readonly RevocationMessage[],
): CatalogEntry => ({
  id: entry.id,
  name: entry.name,
  version: entry.version,
  description: entry.description,
  category: getCategory(entry),
  feature: entry.contributes?.feature ?? '',
  tabKinds: entry.contributes?.tabKinds.map((one) => one.kind) ?? [],
  isAvailable: entry.state === CATALOG_STATE.AVAILABLE,
  auditStatus: isAuditStatus(entry.auditStatus) ? entry.auditStatus : null,
  provenance: getProvenance(entry),
  audits: getAudits(entry),
  revocations: revocations
    .filter((one) => one.id === entry.id)
    .map((one) => ({ version: one.version, reason: one.reason })),
})

/**
 * Every entry of the catalog read through `pluginCatalog`, each with the versions of its plugin the
 * public registry revokes, and the sources that failed. A catalog that cannot be read answers why,
 * and a catalog that lists nothing says so.
 */
export const createCatalogReader =
  (pluginCatalog: WindowClients['pluginCatalog']) => async (): Promise<Result<CatalogListing>> => {
    const answer = await pluginCatalog.list()
    if (!answer.ok) {
      return {
        ok: false,
        error: answer.error.error === 'unavailable' ? answer.error.message : 'it lists nothing',
      }
    }
    return {
      ok: true,
      value: {
        entries: answer.value.entries.map((entry) => createEntry(entry, answer.value.revocations)),
        sourceFailures: answer.value.sourceErrors.map((one) => ({
          source: one.source,
          message: one.message,
        })),
      },
    }
  }

export type CatalogReader = ReturnType<typeof createCatalogReader>
