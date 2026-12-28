/**
 * The appearance of the window and its palette: the theme and mode the settings name, applied to the
 * page and kept in step with the themes the application reports, and chosen from the palette with the
 * language.
 */
import { onMounted, onUnmounted, ref, watch, type Ref } from 'vue'
import { MANIFEST_NAME_KEY, getManifestText } from '@numen/plugin-host'
import { runInBackground } from '@numen/ui'
import { createAppearanceOutput, type NoticeQueue } from '@numen/workbench'
import type { PluginLister } from '@/entities/plugin'
import type { WindowClients } from '@/shared/api/clients'
import { formatError } from '@/shared/api/errors'
import { t } from '@/shared/lib/t'
import { WINDOW_SOURCE } from '@/shared/lib/window'
import { createWindowAppearance, type ThemeClient } from '../api/theme'
import { useAppearancePalette } from './useAppearancePalette'

/** The calls of the appearance, and the language the settings name. */
export interface AppearanceApi {
  readonly themes: ThemeClient
  readonly listPlugins: PluginLister
  readonly settings: Pick<WindowClients['settingsService'], 'writeSettings'>
  readonly language: Readonly<Ref<string>>
}

export function useAppearance(api: AppearanceApi, notices: NoticeQueue) {
  const { themes, listPlugins, settings, language } = api
  const showError = (text: string) => notices.show(WINDOW_SOURCE, text, 'error')
  const pluginNames = ref<ReadonlyMap<string, string>>(new Map())
  const appearance = createWindowAppearance({
    core: themes,
    output: createAppearanceOutput(),
    words: {
      get unlisted() {
        return t('appearance.unlisted')
      },
      get themeUnreadable() {
        return t('appearance.unreadable')
      },
    },
    write: showError,
  })
  watch(appearance.state.lost, (text) => {
    if (text !== '') showError(text)
  })

  /** The plugin names read again, so a group is titled with the name the host holds now. */
  const refreshPluginNames = async () => {
    try {
      pluginNames.value = new Map((await listPlugins()).map((one) => [one.id, one.name]))
    } catch (error) {
      showError(formatError(error))
    }
  }

  const palette = useAppearancePalette({
    appearance,
    language,
    getPluginName: (pluginId) =>
      getManifestText(pluginId, MANIFEST_NAME_KEY, pluginNames.value.get(pluginId) ?? pluginId),
    writeChoice: (theme, mode) =>
      themes
        .writeAppearance(theme, mode)
        .then((answer) => (answer.ok ? '' : answer.error.message))
        .catch((error: unknown) => formatError(error)),
    writeLanguage: (choice) =>
      settings
        .writeSettings({
          settings: [{ keyPath: ['app', 'appearance', 'language'], value: JSON.stringify(choice) }],
        })
        .then(() => '')
        .catch((error: unknown) => formatError(error)),
    onOpen: async () => {
      await Promise.all([refreshPluginNames(), appearance.reload()])
    },
    write: showError,
  })

  onMounted(() => {
    runInBackground(appearance.start(), (error: unknown) => showError(formatError(error)))
  })
  onUnmounted(() => appearance.close())

  return palette
}
