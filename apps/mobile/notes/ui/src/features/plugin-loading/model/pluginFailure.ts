import { ReportedError } from '@numen/result'
import { formatError } from '@/shared/api/errors'
import { createFailureReporter, type ActionFailure } from '@/shared/lib/actionFailure'

const ACTION_FAILED = 'Action failed'
const PLUGIN_FAILED = 'Plugin failed'
const STOPPED = 'it stopped with an unexpected error'

/**
 * Reports what plugins say did not work to `onFailure`: the message a plugin wrote, or an error it did not handle,
 * whose text is shown only when it is written for the person.
 */
export function createPluginFailureReporter(onFailure: (failure: ActionFailure) => void) {
  const report = createFailureReporter(onFailure)
  return {
    reportMessage: (text: string): void => report(ACTION_FAILED, text),
    reportError: (error: unknown): void =>
      report(PLUGIN_FAILED, error instanceof ReportedError ? formatError(error) : STOPPED),
  }
}
