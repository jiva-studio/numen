/**
 * The audit history of each plugin, `catalog/<plugin-id>/audit.json`, as plugin-audit.yml publishes
 * it under `plugins/` of the downloads zone.
 */
import { existsSync, readFileSync } from 'node:fs'
import { join } from 'node:path'

const getAuditFile = (pluginId) => `catalog/${pluginId}/audit.json`

const readRecords = (parsed) => (Array.isArray(parsed?.records) ? parsed.records : [])

/**
 * The reader of each plugin's audit records at `source`, a folder or an https URL holding
 * `catalog/<plugin-id>/audit.json`. A missing file, and every plugin without a source, has none.
 *
 * @param {string | null} source
 * @param {typeof fetch} fetcher
 * @returns {(pluginId: string) => Promise<object[]>}
 */
export const createAuditReader =
  (source, fetcher = fetch) =>
  async (pluginId) => {
    if (!source) return []
    const path = getAuditFile(pluginId)
    if (!source.startsWith('https://')) {
      const file = join(source, path)
      return existsSync(file) ? readRecords(JSON.parse(readFileSync(file, 'utf8'))) : []
    }
    const response = await fetcher(`${source.replace(/\/+$/, '')}/${path}`)
    if (response.status === 404) return []
    if (!response.ok) throw new Error(`${path} was answered with ${response.status}`)
    return readRecords(await response.json())
  }
