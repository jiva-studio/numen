import { describe, expect, it } from 'vitest'
import { flushPromises } from '@vue/test-utils'
import type { Ask, Chat } from '../lib/chat'
import { useChats } from './useChats'

const CHAT: Chat = {
  id: 'march',
  title: 'March',
  when: 'Yesterday',
  turns: [{ isMine: true, text: 'What to plant?' }],
}

const answerWith = (reply: Awaited<ReturnType<Ask>>) => async () => reply

describe('useChats', () => {
  it('starts a chat for a message sent from the views and offers the reply as an answer', async () => {
    const talk = useChats([CHAT], answerWith({ text: '', action: 'Added peas' }), 'Now')
    talk.send('Add peas to the list', null)
    await flushPromises()
    expect(talk.chats.value[0]).toMatchObject({ title: 'Add peas to the list', when: 'Now' })
    expect(talk.answerTurn.value).toMatchObject({ action: 'Added peas', isMine: false })
  })

  it('adds a message sent in a chat to it, with no answer above the bar', async () => {
    const talk = useChats([CHAT], answerWith({ text: 'Peas' }), 'Now')
    talk.send('And in April?', 'march')
    await flushPromises()
    expect(talk.chats.value).toHaveLength(1)
    expect(talk.chats.value[0]?.turns.map((turn) => turn.text)).toEqual([
      'What to plant?',
      'And in April?',
      'Peas',
    ])
    expect(talk.answer.value).toBeNull()
  })

  it('adds the next message from the views to the chat last spoken in', async () => {
    const talk = useChats([CHAT], answerWith({ text: 'Peas' }), 'Now')
    talk.remember('march')
    talk.send('And beans?', null)
    await flushPromises()
    expect(talk.chats.value).toHaveLength(1)
  })

  it('keeps a message no agent answers in its chat, with no answer above the bar', async () => {
    const talk = useChats([], answerWith(null), 'Now')
    talk.send('Add peas', null)
    await flushPromises()
    expect(talk.chats.value[0]?.turns).toStrictEqual([{ isMine: true, text: 'Add peas' }])
    expect(talk.answerTurn.value).toBeNull()
  })

  it('marks a thing the agent did as undone and drops the answer', async () => {
    const talk = useChats([], answerWith({ text: '', action: 'Added peas' }), 'Now')
    talk.send('Add peas', null)
    await flushPromises()
    const { chatId, at } = talk.answer.value!
    talk.undo(chatId, at)
    expect(talk.chats.value[0]?.turns[at]?.isUndone).toBe(true)
    expect(talk.answerTurn.value).toBeNull()
  })
})
