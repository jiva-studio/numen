import { ref } from 'vue'
import { asFailure, asValue, type Result } from '@numen/result'
import { reportFailure, runInBackground } from '@numen/ui'
import { createDevicePreferences, type DevicePreferences } from '@/shared/api/devicePreferences'
import { t } from '@/shared/lib/t'
import type { DictationLanguage } from '../lib/language'
import { readDictationLanguage } from '../lib/language'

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
      error.value = t('dictation.languageLoadError')
    } finally {
      hasLoaded = true
      isBusy.value = false
    }
    return language.value
  }

  async function save(value: DictationLanguage): Promise<Result<undefined, string>> {
    if (isBusy.value || value === language.value) return asValue(undefined)
    isBusy.value = true
    try {
      await preferences.setItem(KEY, value)
      language.value = value
      error.value = ''
      return asValue(undefined)
    } catch {
      return asFailure(t('dictation.languageNotStored'))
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
