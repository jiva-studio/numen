/** What the Code audit tab of a plugin page shows, read from the audits the registry publishes. */
import type { PluginAudit, PluginAuditFinding, PluginAuditSeverity } from './plugins'
import { PLUGIN_WORDS as words } from './words'

/** The findings of one rule and one text in one file, with every line they were found on. */
export interface PluginAuditFindingGroup {
  readonly severity: PluginAuditSeverity
  readonly file: string
  readonly lines: readonly number[]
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
  [finding.severity, finding.rule, finding.file, finding.message, finding.explanation].join(
    '\u0000',
  )

const groupFindings = (findings: readonly PluginAuditFinding[]): PluginAuditFindingGroup[] => {
  const sorted = [...findings].sort(
    (a, b) => SEVERITY_ORDER[a.severity] - SEVERITY_ORDER[b.severity],
  )
  const groups = new Map<string, PluginAuditFindingGroup>()
  for (const finding of sorted) {
    const key = getGroupKey(finding)
    const group = groups.get(key) ?? {
      severity: finding.severity,
      file: finding.file,
      lines: [],
      message: finding.message,
      explanation: finding.explanation,
    }
    groups.set(key, {
      ...group,
      lines: finding.line ? [...group.lines, finding.line] : group.lines,
    })
  }
  return [...groups.values()]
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

/** The text cut at its backticks, each piece between a pair marked as code. */
export const splitAuditText = (text: string): readonly AuditTextPiece[] =>
  text
    .split(/`([^`]+)`/)
    .map((piece, index) => ({ text: piece, isCode: index % 2 === 1 }))
    .filter((piece) => piece.text !== '')

/** Where a finding group is: the file name without its folders and its lines, as `open.go:52, 60`. */
export const getFindingPlace = (group: PluginAuditFindingGroup): string => {
  const name = group.file.split('/').pop() ?? group.file
  return group.lines.length > 0 ? `${name}:${group.lines.join(', ')}` : name
}

const DATE_FORMAT = new Intl.DateTimeFormat('en', {
  day: 'numeric',
  month: 'short',
  year: 'numeric',
  timeZone: 'UTC',
})

/** The day of an ISO 8601 time, like `Dec 5, 2026`; empty for an empty or unreadable time. */
export const formatAuditDate = (iso: string): string => {
  const time = iso ? new Date(iso) : null
  return time && !Number.isNaN(time.getTime()) ? DATE_FORMAT.format(time) : ''
}

const SHORT_COMMIT_LENGTH = 7

/** The commit an audit read, cut to the length a person compares by eye. */
export const formatAuditCommit = (commit: string): string => commit.slice(0, SHORT_COMMIT_LENGTH)

/**
 * The facts of the shown audit: its version, its day, its commit, the model that reviewed the code
 * and the share of the code it read, each where it is known.
 */
export const getAuditFacts = (view: PluginAuditView): readonly PluginAuditFact[] => {
  const { shown, readShare } = view
  if (!shown) return []
  const labels = words.auditFactLabels
  const facts: readonly PluginAuditFact[] = [
    { label: labels.version, value: shown.version, isCode: false },
    { label: labels.auditedAt, value: formatAuditDate(shown.auditedAt), isCode: false },
    { label: labels.commit, value: formatAuditCommit(shown.commit), isCode: true },
    { label: labels.reviewer, value: shown.reviewer, isCode: false },
    {
      label: labels.readShare,
      value: readShare === null ? '' : words.auditReadShare(readShare),
      isCode: false,
    },
  ]
  return facts.filter((fact) => fact.value !== '')
}
