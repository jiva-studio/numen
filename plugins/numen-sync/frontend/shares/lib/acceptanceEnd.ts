/**
 * Pure formatting of the terminal status message for an invitation acceptance flow.
 */
import { t } from '../../lib/t'

/** Returns the status copy for a completed or failed acceptance phase, or empty while in progress. */
export function getAcceptanceEndText(phase: string, reason: string): string {
  switch (phase) {
    case 'received':
      return t('accept.received')
    case 'declined':
      return t('accept.declined')
    case 'used':
      return t('accept.used')
    case 'expired':
      return t('accept.expired')
    case 'failed':
      return reason === '' ? t('accept.failed') : reason
    default:
      return ''
  }
}
