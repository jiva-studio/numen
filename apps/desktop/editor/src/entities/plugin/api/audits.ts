import type { CatalogAudit, CatalogFailure } from '@numen/core-client'
import { asValue, type Result } from '@numen/result'
import type { PluginAudit, PluginAuditSeverity, PluginAuditStatus } from '@numen/plugin-manager'
import type { WindowClients } from '@/shared/api/clients'

const isAuditStatus = (value: string): value is PluginAuditStatus =>
  value === 'pass' || value === 'warn' || value === 'fail'

const getAuditSeverity = (value: string): PluginAuditSeverity =>
  value === 'critical' || value === 'warning' ? value : 'info'

const createAudit = (audit: CatalogAudit, status: PluginAuditStatus): PluginAudit => ({
  version: audit.version,
  commit: audit.commit,
  auditedAt: audit.auditedAt,
  status,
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
})

/**
 * The code audits of a plugin over `pluginCatalog`, of any version, newest first. An audit of a
 * result this window does not know is left out. Where the core cannot answer, the failure is returned.
 */
export const createAuditReader =
  (pluginCatalog: WindowClients['pluginCatalog']) =>
  async (pluginId: string): Promise<AuditAnswer> => {
    const answer = await pluginCatalog.listAudits(pluginId)
    if (!answer.ok) return answer
    return asValue(
      answer.value.flatMap((audit) =>
        isAuditStatus(audit.status) ? [createAudit(audit, audit.status)] : [],
      ),
    )
  }

/** The code audits of a plugin, or why the core gave none. */
export type AuditAnswer = Result<readonly PluginAudit[], CatalogFailure>

export type AuditReader = ReturnType<typeof createAuditReader>
