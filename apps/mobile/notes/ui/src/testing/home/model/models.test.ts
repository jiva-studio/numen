import { describe, expect, it } from 'vitest'
import { flushPromises } from '@vue/test-utils'
import type { HomeChat, Reply } from '../lib/home'
import { useChats } from './useChats'
import { useNoteEdits } from './useNoteEdits'
import { usePage } from './usePage'

const CHAT: HomeChat = {
  id: 'march',
  title: 'March',
  when: 'Yesterday',
  turns: [{ isMine: true, text: 'What to plant?' }],
}

const answerWith = (reply: Reply) => async () => reply

describe('the chats', () => {
  it('start a chat for a message sent from the views and offer the reply as an answer', async () => {
    const talk = useChats([CHAT], answerWith({ text: '', action: 'Added peas' }), 'Now')
    talk.send('Add peas to the list', null)
    await flushPromises()
    expect(talk.chats.value[0]).toMatchObject({ title: 'Add peas to the list', when: 'Now' })
    expect(talk.answerTurn.value).toMatchObject({ action: 'Added peas', isMine: false })
  })

  it('add a message sent in a chat to it, with no answer above the bar', async () => {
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

  it('add the next message from the views to the chat last spoken in', async () => {
    const talk = useChats([CHAT], answerWith({ text: 'Peas' }), 'Now')
    talk.remember('march')
    talk.send('And beans?', null)
    await flushPromises()
    expect(talk.chats.value).toHaveLength(1)
  })

  it('mark a thing the agent did as undone and drop the answer', async () => {
    const talk = useChats([], answerWith({ text: '', action: 'Added peas' }), 'Now')
    talk.send('Add peas', null)
    await flushPromises()
    const { chatId, at } = talk.answer.value!
    talk.undo(chatId, at)
    expect(talk.chats.value[0]?.turns[at]?.isUndone).toBe(true)
    expect(talk.answerTurn.value).toBeNull()
  })
})

describe('the page over the views', () => {
  it('keeps the page shown while it slides away, and puts each note opened first among the recent', () => {
    const pages = usePage()
    pages.open({ kind: 'note', path: 'A.md' })
    pages.open({ kind: 'note', path: 'B.md' })
    pages.open({ kind: 'note', path: 'A.md' })
    expect(pages.recent.value).toEqual(['A.md', 'B.md'])
    expect(pages.layer.value).toBe('page')
    pages.back()
    expect(pages.layer.value).toBe('views')
    expect(pages.shown.value).toEqual({ kind: 'note', path: 'A.md' })
  })
})

describe('the edits of a note', () => {
  it('start from the saved prose and keep the draft when done', () => {
    const edits = useNoteEdits()
    edits.toggle('A.md', 'saved')
    expect(edits.draft.value).toBe('saved')
    edits.draft.value = 'changed'
    edits.toggle('A.md', 'saved')
    expect(edits.isEditing.value).toBe(false)
    expect(edits.getBody('A.md', 'saved')).toBe('changed')
  })
})
