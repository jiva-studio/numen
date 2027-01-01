import { describe, expect, it } from 'vitest'
import { asFailure } from '@numen/result'
import { HistoryRole } from '../acp'
import { createMemoryArchive } from '../testing/chathistorytest'
import { createChatContext } from './context'
import type { TurnOutcome } from './types'

const chatId = 'garden'

async function saveTurn(
  archive: ReturnType<typeof createMemoryArchive>,
  name: string,
  status: TurnOutcome = 'completed',
) {
  const answerId = `${name}-answer`
  await archive.turns.beginTurn({
    chatId,
    runId: name,
    questionId: `${name}-question`,
    answerId,
    parentId: archive.chats.get(chatId)?.at(-1)?.messageId ?? '',
    text: `Question ${name}`,
    agent: '',
    model: '',
  })
  await archive.turns.finishTurn({
    chatId,
    runId: name,
    sequence: 1,
    text: `Answer ${name}`,
    status,
  })
  return answerId
}

const person = (text: string) => ({ role: HistoryRole.PERSON, text })
const agent = (text: string) => ({ role: HistoryRole.AGENT, text })

describe('createChatContext', () => {
  it('reads nothing for a chat that starts', async () => {
    const archive = createMemoryArchive()

    expect(await createChatContext(archive).read(chatId, '')).toEqual({ ok: true, value: [] })
    expect(archive.reads).toEqual([])
  })

  it('reads a saved chat once and continues from memory', async () => {
    const archive = createMemoryArchive()
    const context = createChatContext(archive)
    const first = await saveTurn(archive, 'one')

    const earlier = await context.read(chatId, first)
    if (!earlier.ok) throw new Error(earlier.error.message)
    context.append(earlier.value, { chatId, answerId: 'next', question: 'Next', answer: 'Yes' })
    const following = await context.read(chatId, 'next')

    expect(earlier.value).toEqual([person('Question one'), agent('Answer one')])
    expect(following).toMatchObject({ value: [...earlier.value, person('Next'), agent('Yes')] })
    expect(archive.reads).toHaveLength(1)
  })

  it('reads the chat again after another window continued it', async () => {
    const archive = createMemoryArchive()
    const context = createChatContext(archive)
    await context.read(chatId, await saveTurn(archive, 'one'))

    const latest = await context.read(chatId, await saveTurn(archive, 'two'))

    expect(latest).toMatchObject({
      value: [
        person('Question one'),
        agent('Answer one'),
        person('Question two'),
        agent('Answer two'),
      ],
    })
  })

  it('stops at the requested answer when the archive already has later turns', async () => {
    const archive = createMemoryArchive()
    const first = await saveTurn(archive, 'one')
    await saveTurn(archive, 'two')

    expect(await createChatContext(archive).read(chatId, first)).toMatchObject({
      value: [person('Question one'), agent('Answer one')],
    })
  })

  it.each(['stopped', 'interrupted', 'failed'] as const)(
    'keeps the question of a turn that was %s and leaves out its answer',
    async (status) => {
      const archive = createMemoryArchive()
      const parentId = await saveTurn(archive, 'one', status)

      const earlier = await createChatContext(archive).read(chatId, parentId)

      expect(earlier).toEqual({ ok: true, value: [person('Question one')] })
    },
  )

  it('returns why the archive could not be read', async () => {
    const denied = asFailure({ code: 'permission_denied', message: 'Denied' })

    const context = createChatContext({ getMessages: async () => denied })

    expect(await context.read(chatId, 'answer')).toEqual(denied)
  })
})
