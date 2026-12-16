import { createStreamReader } from '@numen/core-client'
import type { WindowClients } from './clients'

type SettingsService = WindowClients['settingsService']

/**
 * The follower of the settings of the application: `refresh` is called for each batch of the
 * stream of changes, the empty one it opens with too, and the stream is followed again after it
 * was lost, until `close`. `wait` is how long it waits before it follows again.
 */
export function createSettingsFollower(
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
