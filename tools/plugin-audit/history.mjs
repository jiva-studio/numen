/**
 * Reads and updates per-plugin audit history (`plugins/catalog/<plugin-id>/audit.json`)
 * and builds the registry-level audit summary (`plugins/registry/audits.json`).
 */
import { existsSync, mkdirSync, readFileSync, writeFileSync } from 'node:fs'
import { dirname, join } from 'node:path'

const MAX_SUMMARY_RECORDS = 20

/**
 * Reads an existing per-plugin audit history file, or returns an empty history structure.
 *
 * @param {string} file
 * @param {string} pluginId
 * @returns {{ pluginId: string, records: object[] }}
 */
export function readPluginHistory(file, pluginId) {
  if (!file || !existsSync(file)) return { pluginId, records: [] }
  const parsed = JSON.parse(readFileSync(file, 'utf8'))
  return {
    pluginId: parsed?.pluginId ?? pluginId,
    records: Array.isArray(parsed?.records) ? parsed.records : [],
  }
}

/**
 * Prepends `record` to `history` without mutating the original object.
 *
 * @param {{ pluginId: string, records: object[] }} history
 * @param {object} record
 * @returns {{ pluginId: string, records: object[] }}
 */
export function prependAuditRecord(history, record) {
  return {
    pluginId: history.pluginId,
    records: [record, ...(history.records ?? [])],
  }
}

/**
 * Counts findings by severity.
 *
 * @param {{ severity: string }[]} findings
 * @returns {{ critical: number, warning: number, info: number }}
 */
export function countFindings(findings = []) {
  const counts = { critical: 0, warning: 0, info: 0 }
  for (const item of findings) {
    if (item.severity === 'critical') counts.critical += 1
    else if (item.severity === 'warning') counts.warning += 1
    else counts.info += 1
  }
  return counts
}

/**
 * Builds the compact summary entry for `plugins/registry/audits.json` from a plugin's history.
 *
 * @param {{ pluginId: string, records: object[] }} history
 * @returns {object | null}
 */
export function buildAuditSummary(history) {
  const latest = history.records?.[0]
  if (!latest) return null
  return {
    version: latest.version,
    commit: latest.commit,
    auditedAt: latest.auditedAt,
    status: latest.status,
    mode: latest.mode,
    promptVersion: latest.promptVersion,
    model: latest.model ?? null,
    summary: latest.summary,
    findingCounts: countFindings(latest.findings),
    records: history.records.slice(0, MAX_SUMMARY_RECORDS).map((record) => ({
      version: record.version,
      commit: record.commit,
      auditedAt: record.auditedAt,
      status: record.status,
      mode: record.mode,
      promptVersion: record.promptVersion,
      model: record.model ?? null,
      summary: record.summary,
      findings: record.findings ?? [],
    })),
  }
}

/**
 * Writes a plugin's audit history JSON to `<outDir>/catalog/<pluginId>/audit.json`.
 *
 * @param {string} outDir
 * @param {{ pluginId: string, records: object[] }} history
 * @returns {string} written file path
 */
export function writePluginHistory(outDir, history) {
  const file = join(outDir, 'catalog', history.pluginId, 'audit.json')
  mkdirSync(dirname(file), { recursive: true })
  writeFileSync(file, `${JSON.stringify(history, null, 2)}\n`)
  return file
}

/**
 * Writes the combined audit summary index to `<outDir>/registry/audits.json`.
 *
 * @param {string} outDir
 * @param {Record<string, object>} summariesById
 * @param {string} [generatedAt]
 * @returns {string} written file path
 */
export function writeAuditsIndex(outDir, summariesById, generatedAt = new Date().toISOString()) {
  const sorted = Object.fromEntries(
    Object.keys(summariesById)
      .sort((a, b) => a.localeCompare(b))
      .map((id) => [id, summariesById[id]]),
  )
  const file = join(outDir, 'registry', 'audits.json')
  mkdirSync(dirname(file), { recursive: true })
  writeFileSync(file, `${JSON.stringify({ generatedAt, plugins: sorted }, null, 2)}\n`)
  return file
}
