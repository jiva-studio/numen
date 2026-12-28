import { ReportedError } from '@numen/result'
import { formatError } from '@/shared/api/errors'
import { createFailureReporter, type ActionFailure } from '@/shared/lib/actionFailure'
import { t } from '@/shared/lib/t'

/**
 * Reports what plugins say did not work to `onFailure`: the message a plugin wrote, or an error it did not handle,
 * whose text is shown only when it is written for the person.
 */
export function createPluginFailureReporter(onFailure: (failure: ActionFailure) => void) {
  const report = createFailureReporter(onFailure)
  return {
    reportMessage: (text: string): void => report(t('plugins.actionFailed'), text),
    reportError: (error: unknown): void =>
      report(
        t('plugins.pluginFailed'),
        error instanceof ReportedError ? formatError(error) : t('plugins.stopped'),
      ),
  }
}
