/** What the Code audit tab of a plugin page shows, read from the audits the registry publishes. */
import { getLanguage } from '@numen/ui'
import type { PluginAudit, PluginAuditFinding, PluginAuditSeverity } from './plugins'
import { t } from './t'

/** The findings of one rule and one text, shown once whatever files and lines they were found in. */
export interface PluginAuditFindingGroup {
  readonly severity: PluginAuditSeverity
  readonly message: string
  readonly explanation: string
}

/**
 * The audit the tab shows and the rest: the newest audit of `version`, else the newest audit of any
 * version with `isOtherVersion`; its findings grouped, most serious first; the newest audit of each
 * other version audited before it, newest first; and the share of the code the shown audit read, in
 * whole percent, null where unknown.
 */
export interface PluginAuditView {
  readonly shown: PluginAudit | null
  readonly isOtherVersion: boolean
  readonly findings: readonly PluginAuditFindingGroup[]
  readonly earlier: readonly PluginAudit[]
  readonly readShare: number | null
}

/** A fact of the shown audit: what it is, its value, and whether the value is code, as a commit is. */
export interface PluginAuditFact {
  readonly label: string
  readonly value: string
  readonly isCode: boolean
}

/** A piece of a text of an audit: the parts between backticks are code. */
export interface AuditTextPiece {
  readonly text: string
  readonly isCode: boolean
}

const SEVERITY_ORDER: Readonly<Record<PluginAuditSeverity, number>> = {
  critical: 0,
  warning: 1,
  info: 2,
}

const getGroupKey = (finding: PluginAuditFinding): string =>
  [finding.severity, finding.rule, finding.message, finding.explanation].join('\u0000')

const groupFindings = (findings: readonly PluginAuditFinding[]): PluginAuditFindingGroup[] => {
  const sorted = [...findings].sort(
    (a, b) => SEVERITY_ORDER[a.severity] - SEVERITY_ORDER[b.severity],
  )
  const keys = sorted.map(getGroupKey)
  return sorted
    .filter((_, index) => keys.indexOf(keys[index] ?? '') === index)
    .map(({ severity, message, explanation }) => ({ severity, message, explanation }))
}

const getEarlierAudits = (audits: readonly PluginAudit[], shown: PluginAudit): PluginAudit[] => {
  const seen = new Set([shown.version])
  return audits.slice(audits.indexOf(shown) + 1).filter((one) => {
    if (seen.has(one.version)) return false
    seen.add(one.version)
    return true
  })
}

const getReadShare = (audit: PluginAudit): number | null =>
  audit.charsTotal > 0 ? Math.round((100 * audit.charsRead) / audit.charsTotal) : null

/** What the Code audit tab of a plugin at `version` shows of `audits`, newest first. */
export const getAuditView = (audits: readonly PluginAudit[], version: string): PluginAuditView => {
  const shown = audits.find((one) => one.version === version) ?? audits[0] ?? null
  if (!shown)
    return { shown: null, isOtherVersion: false, findings: [], earlier: [], readShare: null }
  return {
    shown,
    isOtherVersion: shown.version !== version,
    findings: groupFindings(shown.findings),
    earlier: getEarlierAudits(audits, shown),
    readShare: getReadShare(shown),
  }
}

/** Only the audit of this version can be compared with its verified build. */
export function getBuildWarning(view: PluginAuditView, buildCommit: string): string {
  if (!view.shown || view.isOtherVersion) return ''
  const auditCommit = view.shown.commit
  const fullCommit = /^[0-9a-f]{40}$/i
  if (!fullCommit.test(auditCommit) || !fullCommit.test(buildCommit)) {
    return t('audit.unverifiedArtifact')
  }
  if (auditCommit.toLowerCase() !== buildCommit.toLowerCase()) {
    return t('audit.differentCommit')
  }
  return ''
}

/** The text cut at its backticks, each piece between a pair marked as code. */
export const splitAuditText = (text: string): readonly AuditTextPiece[] =>
  text
    .split(/`([^`]+)`/)
    .map((piece, index) => ({ text: piece, isCode: index % 2 === 1 }))
    .filter((piece) => piece.text !== '')

/** The day of an ISO 8601 time, like `Dec 5, 2026`; empty for an empty or unreadable time. */
export const formatAuditDate = (iso: string): string => {
  const time = iso ? new Date(iso) : null
  if (!time || Number.isNaN(time.getTime())) return ''
  return new Intl.DateTimeFormat(getLanguage(), {
    day: 'numeric',
    month: 'short',
    year: 'numeric',
    timeZone: 'UTC',
  }).format(time)
}

const SHORT_COMMIT_LENGTH = 7

const formatAuditCommit = (commit: string): string => commit.slice(0, SHORT_COMMIT_LENGTH)

/**
 * The facts of the shown audit: its version, its day, its commit, the model that reviewed the code
 * and the share of the code it read, each where it is known.
 */
export const getAuditFacts = (view: PluginAuditView): readonly PluginAuditFact[] => {
  const { shown, readShare } = view
  if (!shown) return []
  const facts: readonly PluginAuditFact[] = [
    { label: t('audit.fact.version'), value: shown.version, isCode: false },
    { label: t('audit.fact.auditedAt'), value: formatAuditDate(shown.auditedAt), isCode: false },
    { label: t('audit.fact.commit'), value: formatAuditCommit(shown.commit), isCode: true },
    { label: t('audit.fact.reviewer'), value: shown.reviewer, isCode: false },
    {
      label: t('audit.fact.readShare'),
      value: readShare === null ? '' : `${readShare}%`,
      isCode: false,
    },
  ]
  return facts.filter((fact) => fact.value !== '')
}

/** What an audit of an earlier version says under its version: its day and its commit, as `Jan 10, 2026 · 1a2b3c4`. */
export const getAuditRecordNote = (audit: PluginAudit): string =>
  [formatAuditDate(audit.auditedAt), formatAuditCommit(audit.commit)]
    .filter((one) => one !== '')
    .join(' · ')
