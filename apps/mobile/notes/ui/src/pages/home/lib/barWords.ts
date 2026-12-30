import type { FloatingBarWords } from '@numen/mobile-ui'
import { t } from '@/shared/lib/t'
import type { HomePage } from './home'

interface BarState {
  readonly vault: string
  readonly view: string
  readonly page: HomePage['kind'] | 'none'
  readonly isNaming: boolean
  readonly isAiOff: boolean
}

/**
 * The field and its placeholder name the vault to search, or the chats over their list, or ask for the title while a
 * new note is named; on a chat the message field continues it. While the AI services are off the agent button says so.
 */
export function getBarWords({ vault, view, page, isNaming, isAiOff }: BarState): FloatingBarWords {
  const searched = view === 'chats' ? t('chat.searchChats') : t('home.search', { vault })
  const search = isNaming ? t('home.noteTitle') : searched
  const getAgentLabel = (label: string): string =>
    isAiOff ? t('home.message.off', { label }) : label
  return {
    views: t('home.views'),
    search,
    closeSearch: isNaming ? t('common.back') : t('home.closeSearch'),
    searchPlaceholder: search,
    message: {
      fieldLabel: t('home.message.field'),
      placeholder: page === 'chat' ? t('chat.continueChat') : t('home.message.ask'),
      listening: t('home.message.listening'),
      openLabel: getAgentLabel(t('home.message.ask')),
      sendLabel: getAgentLabel(t('home.message.send')),
      talkLabel: getAgentLabel(t('home.message.startDictation')),
      stopLabel: t('home.message.stopDictation'),
      clearLabel: t('home.message.clear'),
      closeLabel: t('common.back'),
    },
  }
}
