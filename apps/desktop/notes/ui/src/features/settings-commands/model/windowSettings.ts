import { computed, watch } from 'vue'
import type { ConnectionStore } from '@/entities/connection'
import {
  createChangeFollower,
  createWindowAppearance,
  type SettingsApi,
  type SettingsStore,
  type ThemeClient,
} from '@/entities/settings'
import { formatError } from '@/shared/api/errors'
import type { MessageLog } from '@/shared/model/notices/messages'
import { applyLanguageChoice, findSpokenLanguage, runInBackground, win } from '@numen/ui'
import { createAppearanceOutput } from '@numen/workbench'
import { t } from '@/shared/lib/t'
import { createWindowSettingPalette } from './windowPalette'

/** What the settings of a window are made from. */
export interface WindowSettingsDeps {
  readonly themes: ThemeClient
  readonly watchSettings: SettingsApi['watchSettings']
  readonly rest: SettingsStore
  readonly connections: Pick<ConnectionStore, 'reload'>
  readonly log: MessageLog
  readonly onSizeChanged: () => void
}

const SPEECH_LANGUAGE = 'speech.language'

async function writeSpokenLanguage({ state, write }: SettingsStore): Promise<void> {
  const setting = state.app.value.find((one) => one.key === SPEECH_LANGUAGE)
  if (setting === undefined || setting.value !== undefined) return
  const language = findSpokenLanguage(
    win.navigator.language,
    (setting.activeOptions ?? []).map((one) => one.value),
  )
  if (language !== undefined) {
    await write.writeSetting(['app', ...SPEECH_LANGUAGE.split('.')], language)
  }
}

/**
 * The state of the settings the whole window shows: the appearance and the lists the palette offers
 * for a setting, both kept current by the stream of changes of the settings file.
 */
export function createWindowSettings({
  themes,
  watchSettings,
  rest,
  connections,
  log,
  onSizeChanged,
}: WindowSettingsDeps) {
  const writeSettingsMessage = log.getWriter('configured')
  const appearance = createWindowAppearance({
    core: themes,
    output: createAppearanceOutput(),
    words: {
      get unlisted() {
        return t('appearance.themesUnavailable')
      },
      get themeUnreadable() {
        return t('appearance.themeUnreadable')
      },
    },
    write: log.getWriter('appearance'),
  })
  const reportError = (error: unknown) => writeSettingsMessage(formatError(error), 'error')
  watch(appearance.preview.display.sized, () => onSizeChanged())
  watch(() => rest.read.getSetting(['app', 'appearance', 'language']), applyLanguageChoice)
  const tabsPosition = computed(() =>
    rest.read.getSetting(['app', 'appearance', 'tabsPosition']) === 'bottom' ? 'bottom' : 'top',
  )
  const windowSettingPalette = createWindowSettingPalette({ rest, appearance })
  const changeWatcher = createChangeFollower({
    watchSettings,
    refresh: async (batch) => {
      try {
        await Promise.all([rest.refresh(), appearance.reload(), connections.reload()])
      } finally {
        rest.changes.emit(batch)
      }
    },
  })
  let isFollowing = false
  return {
    appearance,
    tabsPosition,
    settingPalette: windowSettingPalette,
    paletteLists: windowSettingPalette.lists,
    start: async () => {
      if (isFollowing) {
        runInBackground(appearance.reload(), reportError)
      } else {
        isFollowing = true
        runInBackground(appearance.start(), reportError)
        runInBackground(changeWatcher.start(), reportError)
      }
      // The plugins the window starts are named by what this read answers.
      await rest.start()
      runInBackground(writeSpokenLanguage(rest), reportError)
    },
    close: () => {
      changeWatcher.close()
      appearance.close()
    },
  }
}
