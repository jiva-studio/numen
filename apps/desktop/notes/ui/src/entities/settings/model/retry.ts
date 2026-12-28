/**
 * Retry of a plugin whose last start failed.
 */
import { formatError } from '@/shared/api/errors'
import { t } from '@/shared/lib/t'
import { clearMessage, type MessageWriter } from '@/shared/model/notices/messages'
import type { SettingsApi } from '../api/settings'

const toLowerFirst = (text: string): string => text.charAt(0).toLowerCase() + text.slice(1)

/** Notice output, settings refresh and the plugin name lookup of a retry. */
interface RetryOptions {
  readonly askPluginRetry: SettingsApi['retryPlugin']
  readonly notify: MessageWriter
  readonly refresh: () => Promise<void>
  readonly getName: (pluginId: string) => string
}

/**
 * Starts a plugin again. A repeated failure is shown as a notice with the
 * plugin name and the reason; the settings are read again in every case.
 */
export function createPluginRetry(options: RetryOptions) {
  const { askPluginRetry, notify, refresh, getName } = options
  const retryPlugin = async (pluginId: string): Promise<void> => {
    clearMessage(notify)
    try {
      const answer = await askPluginRetry(pluginId)
      if (!answer.ok) {
        notify(
          t('plugins.stopped', { name: getName(pluginId), reason: toLowerFirst(answer.error) }),
          'warning',
        )
      }
    } catch (caughtError) {
      notify(
        t('plugins.retryFailed', { name: getName(pluginId), message: formatError(caughtError) }),
        'error',
      )
    }
    await refresh()
  }

  return { retryPlugin }
}
