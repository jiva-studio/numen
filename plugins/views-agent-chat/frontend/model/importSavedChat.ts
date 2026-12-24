import { asValue, type Result } from '@numen/plugin-sdk'
import type { chathistory } from '@numen/plugin-sdk/contracts'
import type { SavedConversation } from '../lib/saved'

type Saved = Result<undefined, chathistory.HistoryError>

/** Retries of an old tab reserve the same chat, runs and messages. */
export async function getLegacyId(tabId: string, key: string): Promise<string> {
  const bytes = new TextEncoder().encode(JSON.stringify(['agent-chat', tabId, key]))
  const hash = new Uint8Array(await crypto.subtle.digest('SHA-256', bytes))
  const hex = Array.from(hash.slice(0, 16), (byte) => byte.toString(16).padStart(2, '0')).join('')
  return [
    hex.slice(0, 8),
    hex.slice(8, 12),
    hex.slice(12, 16),
    hex.slice(16, 20),
    hex.slice(20),
  ].join('-')
}

function readTurns(saved: SavedConversation) {
  const turns: { text: string; answer: string }[] = []
  for (const turn of saved.turns) {
    const last = turns.at(-1)
    if (turn.voice === 'prompt') turns.push({ text: turn.text, answer: '' })
    else if (last) last.answer += (last.answer ? '\n\n' : '') + turn.text
  }
  return turns
}

export async function importSavedChat(
  api: chathistory.ChatHistoryApi,
  chatId: string,
  saved: SavedConversation,
): Promise<Saved> {
  let parentId = ''
  for (const [position, turn] of readTurns(saved).entries()) {
    const [runId, questionId, answerId] = await Promise.all([
      getLegacyId(chatId, `${position}:run`),
      getLegacyId(chatId, `${position}:question`),
      getLegacyId(chatId, `${position}:answer`),
    ])
    const receipt = await api.turns.beginTurn({
      chatId,
      runId,
      questionId,
      answerId,
      parentId,
      text: turn.text,
      agent: '',
      model: '',
    })
    if (!receipt.ok) return receipt
    const finished = await api.turns.finishTurn({
      chatId,
      runId: receipt.value.runId,
      sequence: 1,
      text: turn.answer,
      status: turn.answer ? 'completed' : 'stopped',
    })
    if (!finished.ok) return finished
    parentId = receipt.value.answerId
  }
  return asValue(undefined)
}
