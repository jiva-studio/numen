import { ref, type Ref } from 'vue'
import { createStreamReader } from '@numen/core-client'
import coreEnglish from '@numen/core-locales/en.json?raw'
import coreRussian from '@numen/core-locales/ru.json?raw'
import { setPluginLocales, type SlotLayout } from '@numen/plugin-host'
import { applyLanguageChoice, createTranslator, getLanguage } from '@numen/ui'
import type { WindowClients } from '@/shared/api/clients'

/** The texts of the core, under no plugin. */
const CORE_TEXTS = { id: '', locales: { en: coreEnglish, ru: coreRussian } }

const setTexts = (plugins: Parameters<typeof setPluginLocales>[0]): void =>
  setPluginLocales([...plugins, CORE_TEXTS], { createTranslator, getLanguage })

type SettingsService = WindowClients['settingsService']

const isLayoutEntry = (value: unknown): boolean =>
  typeof value === 'object' &&
  value !== null &&
  typeof (value as { id?: unknown }).id === 'string' &&
  ['undefined', 'boolean'].includes(typeof (value as { hidden?: unknown }).hidden)

const isSlotLayout = (value: unknown): value is SlotLayout =>
  typeof value === 'object' &&
  value !== null &&
  !Array.isArray(value) &&
  Object.values(value).every((list) => Array.isArray(list) && list.every(isLayoutEntry))

function readLayout(valueJson: string | undefined): SlotLayout | undefined {
  if (!valueJson) return undefined
  try {
    const value: unknown = JSON.parse(valueJson)
    return isSlotLayout(value) ? value : undefined
  } catch {
    return undefined
  }
}

async function readSlotLayouts(
  settings: SettingsService,
  language: Ref<string>,
): Promise<ReadonlyMap<string, SlotLayout>> {
  const { plugins, app } = await settings.getSettings({})
  setTexts(plugins)
  const chosen = app.find((one) => one.key === 'appearance.language')?.valueJson
  language.value = chosen ? String(JSON.parse(chosen)) : 'system'
  applyLanguageChoice(language.value)
  return new Map(
    plugins.flatMap((one) => {
      const layout = readLayout(one.settings.find((setting) => setting.type === 'slots')?.valueJson)
      return layout ? [[one.id, layout] as const] : []
    }),
  )
}

function createSettingsFollower(
  settings: SettingsService,
  refresh: () => Promise<void>,
  wait?: (ms: number) => Promise<void>,
) {
  const abortController = new AbortController()
  let isOpen = true
  const follow = createStreamReader({ isOpen: () => isOpen, setLost: () => undefined, wait })
  return {
    start: () =>
      follow(() => settings.watchSettings({}, { signal: abortController.signal }), refresh),
    close: () => {
      isOpen = false
      abortController.abort()
    },
  }
}

/**
 * The layout of the slots each plugin draws, from its setting of the type slots; a plugin without one has
 * none. `follow` calls `refresh` for each batch of the stream of changes of the settings, the empty one it
 * opens with too, and follows the stream again after it was lost, until `close`.
 */
export interface SlotLayoutSource {
  readonly readLayouts: () => Promise<ReadonlyMap<string, SlotLayout>>
  readonly follow: (refresh: () => Promise<void>) => ReturnType<typeof createSettingsFollower>
}

/**
 * The layouts of the settings of the window, and the language they name, which each read of the layouts
 * applies to the window; `wait` is how long the follower waits before it follows again.
 */
export function createSlotLayoutSource(
  settings: SettingsService,
  wait?: (ms: number) => Promise<void>,
): SlotLayoutSource & { readonly language: Readonly<Ref<string>> } {
  // The core reports its tasks and failures before the settings are read, and also when they cannot be.
  setTexts([])
  const language = ref('system')
  return {
    language,
    readLayouts: () => readSlotLayouts(settings, language),
    follow: (refresh) => createSettingsFollower(settings, refresh, wait),
  }
}
