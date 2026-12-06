/**
 * Reads and updates the audit history of a plugin, `plugins/catalog/<plugin-id>/audit.json`.
 */
import { existsSync, mkdirSync, readFileSync, writeFileSync } from 'node:fs'
import { dirname, join } from 'node:path'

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

