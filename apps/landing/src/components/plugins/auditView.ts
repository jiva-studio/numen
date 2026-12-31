/**
 * The Code audit tab, built from the audit file of a plugin. The page is built with the audit the
 * registry collected, and the browser loads the published audit file over it, so an audit shows
 * as soon as it is uploaded, without a registry run or a site build.
 */
import { formatDate } from './catalog.ts'
import { DOWNLOADS_BASE } from './registry.ts'
import { EN } from '../../scripts/i18n-en.ts'

type AuditFinding = {
  severity: 'critical' | 'warning' | 'info'
  rule?: string
  file: string
  line: number | null
  message: string
  explanation?: string
}

/** Findings of one rule and text in one file, with the lines they were found on. */
type FindingGroup = AuditFinding & { lines: number[] }

const groupFindings = (findings: AuditFinding[]): FindingGroup[] => {
  const groups = new Map<string, FindingGroup>()
  for (const finding of findings) {
    const key = [
      finding.severity,
      finding.rule,
      finding.file,
      finding.message,
      finding.explanation,
    ].join('\u0000')
    const group = groups.get(key) ?? { ...finding, lines: [] }
    if (finding.line) group.lines.push(finding.line)
    groups.set(key, group)
  }
  return [...groups.values()]
}

export type AuditRecord = {
  version: string
  commit: string
  auditedAt: string
  status: string
  model?: string | null
  modelName?: string | null
  summary: string
  coverage?: { charsRead: number; charsTotal: number } | null
  findings?: AuditFinding[]
}

/** Where the plugin is in its repository, for links to the lines of a finding. */
export type AuditSource = { repo: string; path?: string | undefined }

const SEVERITY_ORDER = { critical: 0, warning: 1, info: 2 } as const
const SEVERITY_LABELS = { critical: 'Critical', warning: 'Warning', info: 'Note' } as const

/** The address of the published audit file of the plugin `id`. */
export const getAuditUrl = (id: string): string =>
  `${DOWNLOADS_BASE}/plugins/catalog/${encodeURIComponent(id)}/audit.json`

const escapeHtml = (text: string): string =>
  text
    .replaceAll('&', '&amp;')
    .replaceAll('<', '&lt;')
    .replaceAll('>', '&gt;')
    .replaceAll('"', '&quot;')
    .replaceAll("'", '&#39;')

const renderText = (text: string): string =>
  text
    .split(/`([^`]+)`/)
    .map((piece, index) =>
      index % 2 === 1 ? `<code>${escapeHtml(piece)}</code>` : escapeHtml(piece),
    )
    .join('')

const getStatusLabel = (status: string): string => EN[`plugin_status_${status}`] ?? status

function getBuildWarning(auditCommit: string, buildCommit: string): string {
  const fullCommit = /^[0-9a-f]{40}$/i
  if (!fullCommit.test(auditCommit) || !fullCommit.test(buildCommit)) {
    return 'Source audited, artifact unverified.'
  }
  if (auditCommit.toLowerCase() !== buildCommit.toLowerCase()) {
    return 'The verified build comes from a different commit than the audited source.'
  }
  return ''
}

const renderTime = (iso: string): string =>
  `<time datetime="${escapeHtml(iso)}">${escapeHtml(formatDate(iso))}</time>`

const getFindingUrl = (source: AuditSource, commit: string, finding: FindingGroup): string => {
  const basePath = source.path ? `${source.path}/` : ''
  const anchor = finding.lines[0] ? `#L${finding.lines[0]}` : ''
  return `https://github.com/${source.repo}/blob/${commit || 'main'}/${basePath}${finding.file}${anchor}`
}

const renderFinding = (source: AuditSource, commit: string, finding: FindingGroup): string => {
  const lines = finding.lines.length > 0 ? `:${finding.lines.join(', ')}` : ''
  const place = `${finding.file.split('/').pop() ?? finding.file}${lines}`
  const explanation = finding.explanation
    ? `<span class="plugin-audit__explanation">${renderText(finding.explanation)}</span>`
    : ''
  const link = finding.file
    ? `<a class="plugin-audit__place" href="${escapeHtml(getFindingUrl(source, commit, finding))}" target="_blank" rel="noopener">${escapeHtml(place)}</a>`
    : ''
  return `<li data-severity="${escapeHtml(finding.severity)}"><span class="plugin-audit__severity">${SEVERITY_LABELS[finding.severity]}</span><span>${renderText(finding.message)}${explanation}</span>${link}</li>`
}

function renderSummary(latest: AuditRecord, buildCommit: string): string {
  const warning = getBuildWarning(latest.commit, buildCommit)
  const coverage = latest.coverage
  const readShare =
    coverage && coverage.charsTotal > 0
      ? Math.round((100 * coverage.charsRead) / coverage.charsTotal)
      : null
  const model = latest.modelName ?? latest.model
  return [
    `<p class="plugin-audit__summary" data-status="${escapeHtml(latest.status)}"><strong>${escapeHtml(getStatusLabel(latest.status))}</strong> · ${renderTime(latest.auditedAt)}`,
    model ? `<span> · Reviewed by ${escapeHtml(model)}</span>` : '',
    readShare === null ? '' : `<span> · read ${readShare}% of the code</span>`,
    '</p>',
    warning
      ? `<p class="plugin-audit__summary" data-status="warn"><strong>${escapeHtml(warning)}</strong></p>`
      : '',
    `<p>${renderText(latest.summary)}</p>`,
  ].join('')
}

/**
 * The Code audit tab shows the newest record of `version`, with the others folded away.
 * A match requires both the audit and the verified build to name the full commit.
 */
export function renderAudit(
  records: AuditRecord[],
  version: string,
  source: AuditSource,
  buildCommit = '',
): string {
  const latest = records.find((one) => one.version === version)
  if (!latest) {
    return '<p class="plugin-muted">No automated code audit has been recorded for this plugin yet.</p>'
  }
  const findings = groupFindings(
    [...(latest.findings ?? [])].sort(
      (a, b) => SEVERITY_ORDER[a.severity] - SEVERITY_ORDER[b.severity],
    ),
  )
  const earlier = records.filter((one) => one !== latest)
  return [
    renderSummary(latest, buildCommit),
    findings.length > 0
      ? `<details class="plugin-audit__fold"><summary>Findings (${findings.length})</summary><ul class="plugin-audit__findings">${findings.map((finding) => renderFinding(source, latest.commit, finding)).join('')}</ul></details>`
      : '',
    earlier.length > 0
      ? `<details class="plugin-audit__fold"><summary>Earlier audits (${earlier.length})</summary><ul class="plugin-audit__records">${earlier
          .map(
            (record) =>
              `<li data-status="${escapeHtml(record.status)}"><span>v${escapeHtml(record.version)}</span><strong>${escapeHtml(getStatusLabel(record.status))}</strong>${renderTime(record.auditedAt)}</li>`,
          )
          .join('')}</ul></details>`
      : '',
  ].join('')
}
