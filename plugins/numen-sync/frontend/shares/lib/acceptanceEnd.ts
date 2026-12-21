/**
 * Pure formatting of the terminal status message for an invitation acceptance flow.
 */
import { SHARING_WORDS } from './sharingWords'

/** Returns the status copy for a completed or failed acceptance phase, or empty while in progress. */
export function getAcceptanceEndText(phase: string, reason: string): string {
  switch (phase) {
    case 'received':
      return SHARING_WORDS.receivedDone
    case 'declined':
      return SHARING_WORDS.declinedText
    case 'used':
      return SHARING_WORDS.usedText
    case 'expired':
      return SHARING_WORDS.expiredText
    case 'failed':
      return reason === '' ? SHARING_WORDS.failedText : reason
    default:
      return ''
  }
}
