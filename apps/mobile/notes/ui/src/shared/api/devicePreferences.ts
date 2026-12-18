import { Capacitor } from '@capacitor/core'
import { Preferences } from '@capacitor/preferences'

/** Lightweight preferences for one installation. */
export interface DevicePreferences {
  getItem(key: string): string | null | Promise<string | null>
  setItem(key: string, value: string): void | Promise<void>
}

export function createDevicePreferences(): DevicePreferences {
  if (!Capacitor.isNativePlatform()) {
    const items = new Map<string, string>()
    return {
      getItem: (key) => items.get(key) ?? null,
      setItem: (key, value) => {
        items.set(key, value)
      },
    }
  }

  const pending = new Map<string, Promise<void>>()
  return {
    async getItem(key) {
      await pending.get(key)?.catch(() => undefined)
      const { value } = await Preferences.get({ key })
      return value
    },
    setItem(key, value) {
      const saving = (pending.get(key)?.catch(() => undefined) ?? Promise.resolve())
        .then(() => Preferences.set({ key, value }))
        .finally(() => {
          if (pending.get(key) === saving) pending.delete(key)
        })
      pending.set(key, saving)
      return saving
    },
  }
}
