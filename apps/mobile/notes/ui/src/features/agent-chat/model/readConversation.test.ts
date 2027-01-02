import { describe, expect, it } from 'vitest'
import { chathistorytest } from '@numen/plugin-sdk/contracts/testing'
import { getByteLength } from '@/shared/lib/utf8'
import { readConversation, readReply } from './readConversation'

const MODELS = ['example/heron', 'example/wren']

/** A chat with this many questions, each answered by one of the models in turn. */
async function createLongChat(turns: number) {
  const archive = chathistorytest.createMemoryArchive()
  for (let at = 0; at < turns; at++) {
    await archive.turns.beginTurn({
      chatId: 'garden',
      runId: `run-${at}`,
      questionId: `question-${at}`,
      answerId: `answer-${at}`,
      parentId: at === 0 ? '' : `answer-${at - 1}`,
      text: `Question ${at}`,
      agent: 'numen-agent',
      model: MODELS[at % 2]!,
    })
    await archive.turns.finishTurn({
      chatId: 'garden',
      runId: `run-${at}`,
      sequence: 1,
      text: `Reply ${at}`,
      status: 'completed',
    })
  }
  return archive
}

describe('readReply', () => {
  it('returns the reply with its own question and the model that gave it', async () => {
    const archive = await createLongChat(3)

    expect(await readReply(archive, 'garden', 'answer-1')).toEqual({
      ok: true,
      value: { question: 'Question 1', reply: 'Reply 1', model: 'example/wren' },
    })
  })

  it('fails for a chat that was deleted', async () => {
    const archive = await createLongChat(1)
    await archive.deleteChat('garden')

    expect((await readReply(archive, 'garden', 'answer-0')).ok).toBe(false)
  })
})

describe('readConversation', () => {
  it('reads every stored message, oldest first, past the first page', async () => {
    const read = await readConversation(await createLongChat(30), 'garden', 10_000)

    if (!read.ok) throw new Error(read.error)
    expect(read.value.isTrimmed).toBe(false)
    expect(read.value.text.startsWith('User:\nQuestion 0\n\nAssistant:\nReply 0\n\n')).toBe(true)
    expect(read.value.text.endsWith('User:\nQuestion 29\n\nAssistant:\nReply 29')).toBe(true)
    expect(read.value.text.split('\n\n')).toHaveLength(60)
  })

  it('leaves out the oldest messages over the size and says so', async () => {
    const read = await readConversation(await createLongChat(30), 'garden', 100)

    if (!read.ok) throw new Error(read.error)
    expect(read.value.isTrimmed).toBe(true)
    expect(getByteLength(read.value.text)).toBeLessThanOrEqual(100)
    expect(read.value.text).not.toContain('Question 0')
    expect(read.value.text.endsWith('Assistant:\nReply 29')).toBe(true)
  })

  it('keeps the start of the last message when that one alone is over the size', async () => {
    const read = await readConversation(await createLongChat(1), 'garden', 14)

    expect(read).toEqual({ ok: true, value: { text: 'Assistant:\nRep', isTrimmed: true } })
  })
})
