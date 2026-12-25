import { HistoryRole } from './acp_pb'

/** One earlier message of a conversation, as a request carries it. */
export interface EarlierMessage {
  readonly role: HistoryRole.PERSON | HistoryRole.AGENT
  readonly text: string
}

/** Lists the messages of one turn. A question with no completed answer is alone. */
export const createEarlierTurn = (question: string, answer = ''): readonly EarlierMessage[] => [
  { role: HistoryRole.PERSON, text: question },
  ...(answer.trim() ? [{ role: HistoryRole.AGENT, text: answer } as const] : []),
]
