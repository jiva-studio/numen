/**
 * The language of dictation, a setting of the application. While the settings have none, the language of the phone is
 * written into them.
 */
import { watch } from 'vue'
import { reportFailure, runInBackground, win } from '@numen/ui'
import type { DeclaredSetting, PluginSettingsState } from '@/entities/plugin-settings'
import { findSpokenLanguage } from '../lib/language'

const OWNER = 'app'
const KEY = 'speech.language'
const NAME = `${OWNER}/${KEY}`

const findSetting = (settings: PluginSettingsState): DeclaredSetting | undefined =>
  settings.plugins.value.find((one) => one.id === OWNER)?.settings.find((one) => one.key === KEY)

async function writeSpokenLanguage(settings: PluginSettingsState): Promise<void> {
  const setting = findSetting(settings)
  if (!setting || setting.value !== undefined || NAME in settings.changed) return
  const language = findSpokenLanguage(
    win.navigator.language,
    (setting.options ?? []).map((one) => one.value),
  )
  if (language !== undefined) await settings.write(NAME, language)
}

/** Answers the language chosen, empty while the settings are not read or have none. */
export function useDictationLanguage(
  getSettings: () => PluginSettingsState | undefined,
): () => string {
  watch(
    () => getSettings()?.plugins.value,
    () => {
      const settings = getSettings()
      if (settings) runInBackground(writeSpokenLanguage(settings), reportFailure)
    },
    { immediate: true },
  )
  return () => {
    const settings = getSettings()
    const language = settings && (settings.changed[NAME] ?? findSetting(settings)?.value)
    return typeof language === 'string' ? language : ''
  }
}
