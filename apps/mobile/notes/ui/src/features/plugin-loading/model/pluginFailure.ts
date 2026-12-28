import { PluginStartTimeoutError } from '@numen/plugin-host'
import { ReportedError } from '@numen/result'
import { formatError, logFailure } from '@/shared/api/errors'
import { createFailureReporter, type ActionFailure } from '@/shared/lib/actionFailure'
import { t } from '@/shared/lib/t'

/** Why a plugin did not start, for the page it would show. */
export function formatStartFailure(error: Error): string {
  if (error instanceof PluginStartTimeoutError)
    return t('plugins.startTimedOut', { seconds: error.seconds })
  return error instanceof ReportedError ? formatError(error) : t('plugins.notStarted')
}

/**
 * Reports what plugins say did not work to `onFailure`: the message a plugin wrote, or an error it did not handle,
 * whose text is shown only when it is written for the person and goes to the log otherwise.
 */
export function createPluginFailureReporter(onFailure: (failure: ActionFailure) => void) {
  const report = createFailureReporter(onFailure)
  return {
    reportMessage: (text: string): void => report(t('plugins.actionFailed'), text),
    reportError: (error: unknown): void => {
      if (error instanceof ReportedError) {
        report(t('plugins.pluginFailed'), formatError(error))
        return
      }
      logFailure(error instanceof Error ? error.message : String(error))
      report(
        t('plugins.pluginFailed'),
        error instanceof PluginStartTimeoutError ? formatStartFailure(error) : t('plugins.stopped'),
      )
    },
  }
}
