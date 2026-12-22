import type { ReplyAction } from './chat'
import { WORDS } from '../words'

const ACTION_TEXTS: Readonly<Record<ReplyAction, string>> = { undo: WORDS.undo }

/** Lists the buttons of what the person can do with a reply. */
export function getActionButtons(actions: readonly ReplyAction[]) {
  return actions.map((id) => ({ id, text: ACTION_TEXTS[id] }))
}
