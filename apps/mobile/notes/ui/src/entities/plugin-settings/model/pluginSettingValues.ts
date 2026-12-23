/**
 * The values of the plugin settings for the plugins the window runs, such as the Plex graph: read from the core, and
 * changed each time a setting is written through `api`, which tells every watcher of that setting. A setting with no
 * stored value reads as undefined, and the plugin takes its own default. A value written while a read runs stays when the
 * read answers.
 */
import type { PluginSettingsApi } from '../api/pluginSettings'
import type { SettingValue } from '../lib/declaredSetting'

type Watcher = (value: SettingValue | undefined) => void

export function createPluginSettingValues(source: PluginSettingsApi) {
  const values = new Map<string, SettingValue>()
  const watchers = new Map<string, Set<Watcher>>()
  const writesDuringReads = new Set<Map<string, SettingValue>>()

  async function runRead() {
    const writes = new Map<string, SettingValue>()
    writesDuringReads.add(writes)
    try {
      return { read: await source.read(), writes }
    } finally {
      writesDuringReads.delete(writes)
    }
  }

  const api: PluginSettingsApi = {
    read: async () => {
      const { read, writes } = await runRead()
      if (!read.ok) return read
      values.clear()
      for (const plugin of read.value) {
        for (const setting of plugin.settings) {
          if (setting.value !== undefined) values.set(`${plugin.id}/${setting.key}`, setting.value)
        }
      }
      for (const [name, value] of writes) values.set(name, value)
      return read
    },
    write: async (name, value) => {
      const result = await source.write(name, value)
      if (!result.ok) return result
      values.set(name, value)
      for (const writes of writesDuringReads) writes.set(name, value)
      for (const watcher of watchers.get(name) ?? []) watcher(value)
      return result
    },
  }

  return {
    api,
    getSetting: (pluginId: string, key: string): SettingValue | undefined => values.get(`${pluginId}/${key}`),
    watchSetting: (pluginId: string, key: string, watcher: Watcher): (() => void) => {
      const name = `${pluginId}/${key}`
      const named = watchers.get(name) ?? new Set<Watcher>()
      named.add(watcher)
      watchers.set(name, named)
      return () => {
        named.delete(watcher)
      }
    },
  }
}

export type PluginSettingValues = ReturnType<typeof createPluginSettingValues>
