import { acp } from '@numen/plugin-sdk/contracts'
import type { ChatTurn } from './chat'

/** Lists what the turns of a chat say to the agent of the next message. */
export function listEarlierMessages(turns: readonly ChatTurn[]): readonly acp.EarlierMessage[] {
  return turns.flatMap((turn, index) => {
    if (!turn.isMine) return []
    const reply = turns.at(index + 1)
    const isCompleted = reply && !reply.isMine && !reply.isStopped && !reply.failure
    return acp.createEarlierTurn(turn.text, isCompleted ? reply.text : '')
  })
}
