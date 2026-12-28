import { ref } from 'vue'
import { asFailure, asValue, type Result } from '@numen/result'
import { applyLanguageChoice, reportFailure, runInBackground } from '@numen/ui'
import { createDevicePreferences, type DevicePreferences } from '@/shared/api/devicePreferences'
import { t } from '@/shared/lib/t'

const KEY = 'numen.language'

export function useAppLanguage(preferences: DevicePreferences = createDevicePreferences()) {
  const choice = ref('system')
  const isBusy = ref(true)
  const error = ref('')

  function show(value: string): void {
    choice.value = value
    applyLanguageChoice(value)
  }

  async function load(): Promise<void> {
    try {
      show((await preferences.getItem(KEY)) ?? 'system')
    } catch {
      error.value = t('appLanguage.loadError')
    } finally {
      isBusy.value = false
    }
  }

  async function save(value: string): Promise<Result<undefined, string>> {
    if (isBusy.value) return asValue(undefined)
    isBusy.value = true
    try {
      await preferences.setItem(KEY, value)
      show(value)
      error.value = ''
      return asValue(undefined)
    } catch {
      return asFailure(t('appLanguage.notStored'))
    } finally {
      isBusy.value = false
    }
  }

  runInBackground(load(), reportFailure)
  return { choice, isBusy, error, save }
}
