import { PluginStartTimeoutError } from '@numen/plugin-host'
import { t } from '@/shared/lib/t'
import { formatError } from '@/shared/api/errors'
import type { MessageLog } from '@/shared/model/notices/messages'

/** The name a call to the core gives its errors, whose text formatError replaces by the code's. */
const CONNECT_ERROR = 'ConnectError'

function formatLoadError(error: unknown): string {
  if (error instanceof PluginStartTimeoutError)
    return t('plugins.startTimedOut', { seconds: error.seconds })
  return error instanceof Error && error.name !== CONNECT_ERROR && error.message.trim() !== ''
    ? error.message.trim()
    : formatError(error)
}

/** What a plugin's problems are written as: the name of the plugin, then the problem, in the log of the plugin. */
export function createPluginReports(
  log: Pick<MessageLog, 'getWriter'>,
  getPluginName: (pluginId: string) => string,
) {
  const write = (pluginId: string, text: string, severity: 'warning' | 'error') =>
    log.getWriter(`plugin:${pluginId}`)(text, severity)
  return {
    writeIssue: (pluginId: string, message: string, severity: 'warning' | 'error') =>
      write(pluginId, `${getPluginName(pluginId)}: ${message}`, severity),
    reportViewIssue: (pluginId: string, message: string) =>
      write(pluginId, `${getPluginName(pluginId)}: ${message}`, 'error'),
    reportCommandIssue: (pluginId: string, message: string) =>
      write(pluginId, `${getPluginName(pluginId)}: ${message}`, 'warning'),
    reportError: (pluginId: string, error: unknown) =>
      write(
        pluginId,
        t('plugins.error', { name: getPluginName(pluginId), message: formatError(error) }),
        'error',
      ),
    reportLoadError: (pluginId: string, error: unknown) =>
      write(
        pluginId,
        t('plugins.startFailed', {
          name: getPluginName(pluginId),
          reason: formatLoadError(error),
        }),
        'error',
      ),
  }
}
