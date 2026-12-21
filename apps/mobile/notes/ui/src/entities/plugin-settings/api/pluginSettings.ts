/**
 * The settings of the plugins the settings screen lists: each plugin with the declarations of its settings and the
 * value in force, and the write of one setting. The core of the phone answers only the settings the screen lists.
 */
import { asFailure, asValue, type Result } from '@numen/result'
import { formatError } from '@/shared/api/errors'
import type { SettingsClients } from '@/shared/api/clients'
import type { DeclaredSetting, DeclaringPlugin, SettingValue } from '../lib/declaredSetting'

type ServedSettings = Awaited<ReturnType<SettingsClients['settings']['getSettings']>>
type ServedPlugin = NonNullable<ServedSettings['plugins']>[number]
type ServedSetting = NonNullable<ServedPlugin['settings']>[number]

export interface PluginSettingsApi {
  /** The plugins of the phone that declare a listed setting. */
  read(): Promise<Result<readonly DeclaringPlugin[], string>>
  /** Writes the setting named `<plugin id>/<key>`. */
  write(name: string, value: SettingValue): Promise<Result<undefined, string>>
}

function readJson(text: string): SettingValue | undefined {
  if (!text) return undefined
  try {
    return JSON.parse(text) as SettingValue
  } catch {
    return undefined
  }
}

const readSetting = (served: ServedSetting): DeclaredSetting => ({
  key: served.key,
  type: served.type,
  title: served.title,
  description: served.description,
  default: readJson(served.defaultJson),
  options: served.options.map((one) => ({ value: one.value, title: one.title })),
  min: served.min ?? null,
  max: served.max ?? null,
  step: served.step ?? null,
  value: readJson(served.valueJson),
})

const readPlugin = (served: ServedPlugin): DeclaringPlugin => ({
  id: served.id,
  name: served.name,
  settings: served.settings.map(readSetting),
})

export function createPluginSettingsApi(clients: Pick<SettingsClients, 'settings'>): PluginSettingsApi {
  return {
    read: async () => {
      try {
        const answer = await clients.settings.getSettings({})
        return asValue(answer.plugins.map(readPlugin))
      } catch (error) {
        return asFailure(formatError(error))
      }
    },
    write: async (name, value) => {
      const cut = name.lastIndexOf('/')
      try {
        await clients.settings.writeSettings({
          settings: [{ keyPath: [name.slice(0, cut), name.slice(cut + 1)], value: JSON.stringify(value) }],
        })
        return asValue(undefined)
      } catch (error) {
        return asFailure(formatError(error))
      }
    },
  }
}
