import { t } from '../../../lib/t'
import type { FileFailure } from './cardFileFormat'

/** What a tab says of a file an error keeps from being read or written. No failure is a vault that gave no answer. */
export const getFailureMessage = (failure: FileFailure | null, isRead: boolean): string => {
  if (failure === null) return t('file.unreachable')
  switch (failure.code) {
    case 'deckTooLarge':
      return t('deck.tooLarge', { bytes: failure.bound })
    case 'notADeck':
      return t('deck.notADeck')
    case 'notACardModel':
      return t('cardModel.notACardModel')
    default:
      return isRead ? t('file.notSaved') : t('file.notRead')
  }
}
