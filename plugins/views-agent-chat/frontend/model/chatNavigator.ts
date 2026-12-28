import { asFailure, asValue, type Result } from '@numen/plugin-sdk'
import type { chathistory } from '@numen/plugin-sdk/contracts'
import { getChatOpening, type ChatOpening } from '../lib/chatTarget'
import type { ChatTarget } from '../types'
import { t } from '../lib/t'

type History = Pick<chathistory.ChatHistoryApi, 'getMessages'>
type ShowPage = (opening: ChatOpening, isCurrent: () => boolean) => Promise<void>
type Navigation = Result<undefined, chathistory.HistoryError>

const unavailable = {
  code: 'not_found',
  get message() {
    return t('chat.unavailable')
  },
}

/** The catalogue, a citation and a search hit all open through the vault's history reader. */
export function createChatNavigator(history: History, showPage: ShowPage) {
  let request = 0

  async function open(target: ChatTarget): Promise<Navigation> {
    const own = ++request
    const isCurrent = () => request === own
    const query = target.messageId
      ? { chatId: target.chatId, messageId: target.messageId }
      : { chatId: target.chatId }
    const result = await history.getMessages(query)
    if (!isCurrent()) return asValue(undefined)
    if (!result.ok) return result.error.code === 'not_found' ? asFailure(unavailable) : result
    const opening = getChatOpening(result.value, target)
    if (!opening) return asFailure(unavailable)
    await showPage(opening, isCurrent)
    return asValue(undefined)
  }

  function cancel(): void {
    request++
  }

  return { open, cancel }
}
