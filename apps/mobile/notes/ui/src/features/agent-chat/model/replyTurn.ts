import type { chathistory } from '@numen/plugin-sdk/contracts'
import { asValue, type Result } from '@numen/result'
import { t } from '@/shared/lib/t'
import type { ChatTurn, Reply } from '../lib/chat'

export function getReplyTurn(
  result: Reply,
  answerId: string | undefined,
  saved: Result<undefined, chathistory.HistoryError> | undefined,
  replyText = '',
): ChatTurn {
  return {
    ...result,
    isMine: false,
    ...(answerId ? { messageId: answerId } : {}),
    ...(saved && !saved.ok ? { hasSaveError: true } : {}),
    ...(saved?.ok && replyText ? { replyText } : {}),
  }
}

export function getDisplayedReply(
  answered: Result<Reply, string>,
  partial?: string,
): Result<Reply, string> {
  if (answered.ok || !partial) return answered
  return asValue({
    text: [partial, answered.error].filter(Boolean).join('\n'),
    failure: answered.error,
  })
}

export function withSaveError(
  reply: Reply,
  saved?: Result<undefined, chathistory.HistoryError>,
): Reply {
  if (!saved || saved.ok) return reply
  return {
    ...reply,
    text: [reply.text, t('chat.chatSaveFailed'), saved.error.message].filter(Boolean).join('\n'),
  }
}
