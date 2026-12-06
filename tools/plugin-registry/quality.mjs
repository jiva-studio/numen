/**
 * The quality of a plugin as the registry shows it, from a quality file of
 * `tools/shared/plugin-quality.mjs`. A plugin of this repository takes its file from the downloads
 * zone, where the nightly mutation and coverage workflows write it, and the tests counted in its
 * folder; a plugin of another repository takes the `quality.json` its author publishes, tests
 * included.
 */
import { existsSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import {
  getPluginQualityFile,
  hasTests,
  readQualityFile,
  readTests,
} from '../shared/plugin-quality.mjs'

const readFromFolder = (dir, pluginId) => {
  const file = join(dir, getPluginQualityFile(pluginId))
  return existsSync(file) ? JSON.parse(readFileSync(file, 'utf8')) : null
}

const readFromUrl = async (base, pluginId, fetcher) => {
  const path = getPluginQualityFile(pluginId)
  const response = await fetcher(`${base.replace(/\/+$/, '')}/${path}`)
  if (response.status === 404) return null
  if (!response.ok) throw new Error(`${path} was answered with ${response.status}`)
  return response.json()
}

/**
 * The reader of each plugin's quality file at `source`, a folder or an https URL holding
 * `catalog/<plugin-id>/quality.json` as the downloads zone holds it under `plugins/`, as
 * `readQualityFile` reads it. A missing file, and every file without a source, is null.
 *
 * @param {string | null} source
 * @param {typeof fetch} fetcher
 * @returns {(pluginId: string) => Promise<object | null>}
 */
export const createQualityReader =
  (source, fetcher = fetch) =>
  async (pluginId) => {
    if (source?.startsWith('https://')) {
      return readQualityFile(await readFromUrl(source, pluginId, fetcher), pluginId)
    }
    if (source) return readQualityFile(readFromFolder(source, pluginId), pluginId)
    return null
  }

/**
 * The quality of a plugin in its registry entry: the targets of its quality file and the counts
 * of its tests; null when nothing was measured and no test is counted.
 *
 * @param {ReturnType<typeof readQualityFile>} file - the plugin's quality file
 * @param {'numen' | 'author'} reportedBy
 * @param {{ go: number, typescript: number, stories: number } | null | undefined} tests
 */
export const getQuality = (file, reportedBy, tests) => {
  const targets = file?.targets ?? []
  const counts = readTests(tests)
  return targets.length === 0 && !hasTests(counts) ? null : { reportedBy, targets, tests: counts }
}
