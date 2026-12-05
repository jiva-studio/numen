/**
 * Retry of a plugin whose last start failed.
 */
import { formatError } from '@/shared/api/errors'
import { clearMessage, type MessageWriter } from '@/shared/model/notices/messages'
import type { SettingsApi } from '../api/settings'

/** Notice copy of a retry. */
interface RetryWords {
  readonly formatStopped: (name: string, reason: string) => string
  readonly retryFailed: (name: string, message: string) => string
}

/** Notice output, settings refresh and the plugin name lookup of a retry. */
interface RetryOptions {
  readonly askPluginRetry: SettingsApi['retryPlugin']
  readonly words: RetryWords
  readonly notify: MessageWriter
  readonly refresh: () => Promise<void>
  readonly getName: (pluginId: string) => string
}

/**
 * Starts a plugin again. A repeated failure is shown as a notice with the
 * plugin name and the reason; the settings are read again in every case.
 */
export function createPluginRetry(options: RetryOptions) {
  const { askPluginRetry, words, notify, refresh, getName } = options
  const retryPlugin = async (pluginId: string): Promise<void> => {
    clearMessage(notify)
    try {
      const answer = await askPluginRetry(pluginId)
      if (!answer.ok) notify(words.formatStopped(getName(pluginId), answer.error), 'warning')
    } catch (caughtError) {
      notify(words.retryFailed(getName(pluginId), formatError(caughtError)), 'error')
    }
    await refresh()
  }

  return { retryPlugin }
}
