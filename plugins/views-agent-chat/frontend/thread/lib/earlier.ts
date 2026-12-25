import { acp } from '@numen/plugin-sdk/contracts'
import type { Turn } from '../../types'

/** Lists what the turns of a conversation say to the agent of the next question. */
export function listEarlierMessages(turns: readonly Turn[]): readonly acp.EarlierMessage[] {
  const exchanges: { prompt: Turn; answers: string[] }[] = []
  for (const turn of turns) {
    if (turn.voice === 'prompt') exchanges.push({ prompt: turn, answers: [] })
    else if (turn.voice === 'response') exchanges.at(-1)?.answers.push(turn.text)
  }
  return exchanges.flatMap(({ prompt, answers }) =>
    acp.createEarlierTurn(prompt.text, prompt.isUnanswered ? '' : answers.join('\n\n')),
  )
}
