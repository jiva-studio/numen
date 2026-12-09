import type { CatalogAudit } from '@numen/core-client'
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
 * result this window does not know is left out, and none are returned where the core cannot answer.
 */
export const createAuditReader =
  (pluginCatalog: WindowClients['pluginCatalog']) =>
  async (pluginId: string): Promise<readonly PluginAudit[]> => {
    const answer = await pluginCatalog.listAudits(pluginId)
    if (!answer.ok) return []
    return answer.value.flatMap((audit) =>
      isAuditStatus(audit.status) ? [createAudit(audit, audit.status)] : [],
    )
  }

export type AuditReader = ReturnType<typeof createAuditReader>
