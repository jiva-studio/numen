/**
 * The Code audit tab, built from the audit file of a plugin. The page is built with the audit the
 * registry collected, and the browser loads the published audit file over it, so an audit shows
 * as soon as it is uploaded, without a registry run or a site build.
 */
import { formatDate } from './catalog.ts'
import { DOWNLOADS_BASE } from './registry.ts'
import { EN } from '../../scripts/i18n-en.ts'

export type AuditFinding = {
  severity: 'critical' | 'warning' | 'info'
  file: string
  line: number | null
  message: string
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

/** `text` as HTML, its backtick spans as code. */
const renderText = (text: string): string =>
  text
    .split(/`([^`]+)`/)
    .map((piece, index) =>
      index % 2 === 1 ? `<code>${escapeHtml(piece)}</code>` : escapeHtml(piece),
    )
    .join('')

const getStatusLabel = (status: string): string => EN[`plugin_status_${status}`] ?? status

const renderTime = (iso: string): string =>
  `<time datetime="${escapeHtml(iso)}">${escapeHtml(formatDate(iso))}</time>`

const getFindingUrl = (source: AuditSource, commit: string, finding: AuditFinding): string => {
  const basePath = source.path ? `${source.path}/` : ''
  const anchor = finding.line ? `#L${finding.line}` : ''
  return `https://github.com/${source.repo}/blob/${commit || 'main'}/${basePath}${finding.file}${anchor}`
}

const renderFinding = (source: AuditSource, commit: string, finding: AuditFinding): string => {
  const place = `${finding.file.split('/').pop() ?? finding.file}${finding.line ? `:${finding.line}` : ''}`
  const link = finding.file
    ? `<a class="plugin-audit__place" href="${escapeHtml(getFindingUrl(source, commit, finding))}" target="_blank" rel="noopener">${escapeHtml(place)}</a>`
    : ''
  return `<li data-severity="${escapeHtml(finding.severity)}"><span class="plugin-audit__severity">${SEVERITY_LABELS[finding.severity]}</span><span>${renderText(finding.message)}</span>${link}</li>`
}

/**
 * The HTML of the Code audit tab for the audit records `records`, newest first: the newest record
 * of `version` with its findings, and the others folded away.
 */
export function renderAudit(records: AuditRecord[], version: string, source: AuditSource): string {
  const latest = records.find((one) => one.version === version)
  if (!latest) {
    return '<p class="plugin-muted">No automated code audit has been recorded for this plugin yet.</p>'
  }
  const coverage = latest.coverage
  const readShare =
    coverage && coverage.charsTotal > 0
      ? Math.round((100 * coverage.charsRead) / coverage.charsTotal)
      : null
  const model = latest.modelName ?? latest.model
  const findings = [...(latest.findings ?? [])].sort(
    (a, b) => SEVERITY_ORDER[a.severity] - SEVERITY_ORDER[b.severity],
  )
  const earlier = records.filter((one) => one !== latest)
  return [
    `<p class="plugin-audit__summary" data-status="${escapeHtml(latest.status)}"><strong>${escapeHtml(getStatusLabel(latest.status))}</strong> · ${renderTime(latest.auditedAt)}`,
    model ? `<span> · Reviewed by ${escapeHtml(model)}</span>` : '',
    readShare === null ? '' : `<span> · read ${readShare}% of the code</span>`,
    '</p>',
    `<p>${renderText(latest.summary)}</p>`,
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
