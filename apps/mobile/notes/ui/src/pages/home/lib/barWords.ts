import type { FloatingBarWords } from '@numen/mobile-ui'
import { t } from '@/shared/lib/t'

/**
 * The field and its placeholder name the vault to search, or ask for the title while a new note is named; on a chat the
 * message field continues it.
 */
export function getBarWords(vault: string, isChat: boolean, isNaming = false): FloatingBarWords {
  const search = isNaming ? t('home.noteTitle') : t('home.search', { vault })
  return {
    views: t('home.views'),
    search,
    closeSearch: isNaming ? t('common.back') : t('home.closeSearch'),
    searchPlaceholder: search,
    message: {
      fieldLabel: t('home.message.field'),
      placeholder: isChat ? t('chat.continueChat') : t('home.message.ask'),
      listening: t('home.message.listening'),
      openLabel: t('home.message.ask'),
      sendLabel: t('home.message.send'),
      talkLabel: t('home.message.startDictation'),
      stopLabel: t('home.message.stopDictation'),
      clearLabel: t('home.message.clear'),
      closeLabel: t('common.back'),
    },
  }
}
