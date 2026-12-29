import type { FloatingBarWords } from '@numen/mobile-ui'
import { t } from '@/shared/lib/t'
import type { HomePage } from './home'

/**
 * The field and its placeholder name the vault to search, or the chats over their list, or ask for the title while a
 * new note is named; on a chat the message field continues it.
 */
export function getBarWords(
  vault: string,
  view: string,
  page: HomePage['kind'] | 'none',
  isNaming: boolean,
): FloatingBarWords {
  const searched = view === 'chats' ? t('chat.searchChats') : t('home.search', { vault })
  const search = isNaming ? t('home.noteTitle') : searched
  return {
    views: t('home.views'),
    search,
    closeSearch: isNaming ? t('common.back') : t('home.closeSearch'),
    searchPlaceholder: search,
    message: {
      fieldLabel: t('home.message.field'),
      placeholder: page === 'chat' ? t('chat.continueChat') : t('home.message.ask'),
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
