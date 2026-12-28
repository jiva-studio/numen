import { t, type TextKey } from '@/shared/lib/t'
import type { ReplyAction } from './chat'

const ACTION_TEXTS: Readonly<Record<ReplyAction, TextKey>> = { undo: 'chat.undo' }

/** Lists the buttons of what the person can do with a reply. */
export function getActionButtons(actions: readonly ReplyAction[]) {
  return actions.map((id) => ({ id, text: t(ACTION_TEXTS[id]) }))
}
