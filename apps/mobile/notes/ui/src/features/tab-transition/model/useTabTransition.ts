import { ref } from 'vue'
import { asFailure, asValue, type Result } from '@numen/result'
import { reportFailure, runInBackground } from '@numen/ui'
import { createDevicePreferences, type DevicePreferences } from '@/shared/api/devicePreferences'
import { t } from '@/shared/lib/t'

const KEY = 'numen.tabs.transition'

export function useTabTransition(preferences: DevicePreferences = createDevicePreferences()) {
  const isSimple = ref(true)
  const isBusy = ref(true)
  const error = ref('')
  const isKnown = ref(false)

  async function load(): Promise<void> {
    try {
      isSimple.value = (await preferences.getItem(KEY)) !== 'standard'
      isKnown.value = true
    } catch {
      error.value = t('tabTransition.loadError')
    } finally {
      isBusy.value = false
    }
  }

  async function save(value: boolean): Promise<Result<undefined, string>> {
    if (isBusy.value || (isKnown.value && value === isSimple.value)) return asValue(undefined)
    isBusy.value = true
    try {
      await preferences.setItem(KEY, value ? 'simple' : 'standard')
      isSimple.value = value
      isKnown.value = true
      error.value = ''
      return asValue(undefined)
    } catch {
      return asFailure(t('tabTransition.notStored'))
    } finally {
      isBusy.value = false
    }
  }

  runInBackground(load(), reportFailure)
  return { isSimple, isKnown, isBusy, error, save }
}
