import { ref } from 'vue'
import { reportFailure, runInBackground } from '@numen/ui'
import { createDevicePreferences, type DevicePreferences } from '@/shared/api/devicePreferences'
import type { DictationLanguage } from '../lib/language'
import { readDictationLanguage } from '../lib/language'
import { WORDS } from '../words'

const KEY = 'numen.dictation.language'

export function useDictationLanguage(preferences: DevicePreferences = createDevicePreferences()) {
  const language = ref<DictationLanguage>('auto')
  const isBusy = ref(true)
  const error = ref('')
  let hasLoaded = false

  async function load(): Promise<DictationLanguage> {
    try {
      language.value = readDictationLanguage(await preferences.getItem(KEY))
    } catch {
      error.value = WORDS.languageLoadError
    } finally {
      hasLoaded = true
      isBusy.value = false
    }
    return language.value
  }

  /** Returns why the language was not saved, empty when it was. */
  async function save(value: DictationLanguage): Promise<string> {
    if (isBusy.value || value === language.value) return ''
    isBusy.value = true
    try {
      await preferences.setItem(KEY, value)
      language.value = value
      error.value = ''
      return ''
    } catch {
      return WORDS.languageNotStored
    } finally {
      isBusy.value = false
    }
  }

  const initialLanguage = load()
  runInBackground(initialLanguage, reportFailure)

  function getLanguage(): DictationLanguage | Promise<DictationLanguage> {
    return hasLoaded ? language.value : initialLanguage
  }

  return { language, isBusy, error, getLanguage, save }
}
