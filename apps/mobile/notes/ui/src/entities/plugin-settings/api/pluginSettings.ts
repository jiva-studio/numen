/**
 * The settings of the plugins the settings screen lists: each plugin with the declarations of its settings and the
 * value in force, and the write of one setting. The core of the phone answers only the settings the screen lists.
 */
import coreEnglish from '@numen/core-locales/en.json?raw'
import { setPluginLocales } from '@numen/plugin-host'
import { asFailure, asValue, type Result } from '@numen/result'
import { createTranslator } from '@numen/ui'
import { formatCallClause, formatError } from '@/shared/api/errors'
import type { SettingsClients } from '@/shared/api/clients'
import type { DeclaredSetting, DeclaringPlugin, SettingValue } from '../lib/declaredSetting'

/** The owner of the settings of the application, which are read as those of a plugin. */
const APP = 'app'
/** The texts of the core, under no plugin. */
const CORE_TEXTS = {
  id: '',
  locales: {
    en: coreEnglish,
    // Stryker disable StringLiteral,BooleanLiteral,ObjectLiteral: Vite requires literal glob arguments
    ...import.meta.glob<string>('@numen/core-locales/*.json', {
      eager: true,
      query: '?raw',
      import: 'default',
    }),
    // Stryker restore StringLiteral,BooleanLiteral,ObjectLiteral
  },
}

const setTexts = (plugins: Parameters<typeof setPluginLocales>[0]): void =>
  setPluginLocales([...plugins, CORE_TEXTS], createTranslator)

type ServedSettings = Awaited<ReturnType<SettingsClients['settings']['getSettings']>>
type ServedPlugin = NonNullable<ServedSettings['plugins']>[number]
type ServedSetting = NonNullable<ServedPlugin['settings']>[number]

export interface PluginSettingsApi {
  /**
   * The plugins of the phone, and the application under the id `app`, that declare a listed setting, with every value
   * written before the read answers.
   */
  read(): Promise<Result<readonly DeclaringPlugin[], string>>
  /** Writes the setting named `<plugin id>/<key>`, or `app/<path joined with dots>`; the failure is a clause that says why. */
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
  options: (served.optionsFrom ? served.activeOptions : served.options).map((one) => ({
    value: one.value,
    title: one.title,
  })),
  optionsFrom: served.optionsFrom,
  min: served.min ?? null,
  max: served.max ?? null,
  step: served.step ?? null,
  value: readJson(served.valueJson),
})

function readPlugin(served: ServedPlugin, values: SettingValue | undefined): DeclaringPlugin {
  const settings = served.settings.map(readSetting)
  const stored = values && typeof values === 'object' ? Reflect.get(values, served.id) : undefined
  const saved = stored && typeof stored === 'object' ? Reflect.get(stored, 'enabled') : undefined
  const index = settings.findIndex((setting) => setting.key === 'enabled')
  const declared = settings[index]
  const value = typeof saved === 'boolean' ? saved : declared?.value
  const enabled = typeof value === 'boolean' ? value : !served.isOffByDefault
  if (declared) settings[index] = { ...declared, value: enabled }
  else settings.push({ key: 'enabled', type: 'boolean', title: served.name, value: enabled })
  return { id: served.id, name: served.name, capabilities: served.capabilities, settings }
}

function getPath(name: string): string[] {
  const cut = name.lastIndexOf('/')
  const [owner, key] = [name.slice(0, cut), name.slice(cut + 1)]
  return owner === APP ? [owner, ...key.split('.')] : [owner, key]
}

export function createPluginSettingsApi(
  clients: Pick<SettingsClients, 'settings'>,
): PluginSettingsApi {
  // The core reports its tasks and failures before the settings are read, and also when they cannot be.
  setTexts([])

  let latest = 0n

  /** Reads the settings; an answer older than one of the core already taken is read again. */
  async function getLatestSettings(): Promise<ServedSettings> {
    let answer = await clients.settings.getSettings({})
    while (answer.version < latest) answer = await clients.settings.getSettings({})
    latest = answer.version
    setTexts(answer.plugins)
    return answer
  }

  return {
    read: async () => {
      try {
        const answer = await getLatestSettings()
        const app =
          answer.app.length > 0
            ? [{ id: APP, name: '', settings: answer.app.map(readSetting) }]
            : []
        const values = readJson(answer.settingsJson)
        return asValue([...answer.plugins.map((plugin) => readPlugin(plugin, values)), ...app])
      } catch (error) {
        return asFailure(formatError(error))
      }
    },
    write: async (name, value) => {
      try {
        const { version } = await clients.settings.writeSettings({
          settings: [{ keyPath: getPath(name), value: JSON.stringify(value) }],
        })
        if (version > latest) latest = version
        return asValue(undefined)
      } catch (error) {
        return asFailure(formatCallClause(error))
      }
    },
  }
}
