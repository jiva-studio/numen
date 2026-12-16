import type { WindowClients } from '@/shared/api/clients'
import { createSettingsFollower } from '@/shared/api/settingsFollower'

type SettingsService = WindowClients['settingsService']

const getField = (value: unknown, key: string): unknown =>
  typeof value === 'object' && value !== null ? Reflect.get(value, key) : undefined

/** The value of `appearance.scrollBars` in the settings in force, and nothing where it cannot be read. */
function readScrollBars(settingsJson: string): unknown {
  try {
    return getField(getField(getField(JSON.parse(settingsJson), 'app'), 'appearance'), 'scrollBars')
  } catch {
    return undefined
  }
}

/** The setting of the scroll bars, read and followed over the settings of the application. */
export interface ScrollBarsSource {
  readonly readSetting: () => Promise<unknown>
  readonly follow: (refresh: () => Promise<void>) => ReturnType<typeof createSettingsFollower>
}

/** The source of the setting of the scroll bars; `wait` is how long the follower waits before it follows again. */
export function createScrollBarsSource(
  settings: SettingsService,
  wait?: (ms: number) => Promise<void>,
): ScrollBarsSource {
  return {
    readSetting: async () => readScrollBars((await settings.getSettings({})).settingsJson),
    follow: (refresh) => createSettingsFollower(settings, refresh, wait),
  }
}
