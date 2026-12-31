import type { chathistory } from '@numen/plugin-sdk/contracts'
import { describe, expect, it, vi } from 'vitest'
import { shallowRef } from 'vue'
import type { Chat, ChatTurn, RunReplies } from '../lib/chat'
import { isSameTranscript, restoreRuns } from './restoreRuns'

const first = '2026-12-01T10:00:00Z'
const last = '2026-12-01T10:05:00Z'

function createPage(messages: readonly chathistory.SavedMessage[]): chathistory.MessagePage {
  return {
    chat: {
      chatId: 'one',
      title: 'Draft',
      sourceRevision: 1,
      createdAt: first,
      lastMessageAt: last,
      lastModifiedAt: last,
    },
    messages,
    revision: 1,
    hasEarlier: false,
    hasLater: false,
  }
}

function createMessage(messageId: string, runId: string): chathistory.SavedMessage {
  return {
    messageId,
    runId,
    parentId: 'question',
    sequence: 1,
    role: 'assistant',
    text: 'Reply',
    status: 'completed',
    isInterrupted: false,
    error: '',
    agent: '',
    model: '',
  }
}

function createChat(id: string, turns: readonly ChatTurn[]): Chat {
  return { id, title: 'Draft', when: first, turns }
}

describe('the visible transcript', () => {
  const reply: ChatTurn = { messageId: 'answer', isMine: false, text: 'Reply' }

  it('distinguishes missing and empty transcripts', () => {
    expect(isSameTranscript(undefined, undefined)).toBe(true)
    expect(isSameTranscript(undefined, [])).toBe(false)
    expect(isSameTranscript([], undefined)).toBe(false)
    expect(isSameTranscript([], [])).toBe(true)
  })

  it('compares message order, identity and text', () => {
    const other = { ...reply, messageId: 'second' }
    expect(isSameTranscript([reply], [{ ...reply, run: 'new' }])).toBe(true)
    expect(isSameTranscript([reply], [other])).toBe(false)
    expect(isSameTranscript([reply], [{ ...reply, text: 'Edited' }])).toBe(false)
    expect(isSameTranscript([reply], [reply, other])).toBe(false)
    expect(isSameTranscript([reply, other], [other, reply])).toBe(false)
  })
})

describe('restoring changes to notes', () => {
  it('skips questions and replies with a known run', async () => {
    const chats = shallowRef([
      createChat('one', [{ messageId: 'answer', isMine: false, text: 'Reply', run: 'known' }]),
    ])
    const page = createPage([
      { ...createMessage('question', 'known'), role: 'user' },
      createMessage('answer', 'known'),
    ])
    const read = vi.fn(async (): Promise<RunReplies> => new Map())
    await restoreRuns(chats, page, read)
    expect(read).not.toHaveBeenCalled()
  })

  it('reads unknown and undone runs from the first message time', async () => {
    const known = { messageId: 'known', text: 'Already seen', isMine: false, run: 'one' }
    const undone = {
      messageId: 'undone',
      text: 'Reply',
      isMine: false,
      run: 'two',
      undo: { isOffered: false },
    }
    const fresh = { messageId: 'fresh', text: 'Reply', isMine: false }
    const other = createChat('other', [fresh])
    const chats = shallowRef([other, createChat('one', [known, undone, fresh])])
    const page = createPage([
      { ...createMessage('known', 'one'), at: last },
      { ...createMessage('question', 'two'), role: 'user', at: first },
      createMessage('undone', 'two'),
      createMessage('fresh', 'three'),
    ])
    const read = vi.fn(
      async (): Promise<RunReplies> =>
        new Map([
          ['two', { run: 'two', changes: [{ path: 'New.md' }] }],
          ['three', { run: 'three', undo: { isOffered: false } }],
        ]),
    )
    await restoreRuns(chats, page, read)
    expect(read).toHaveBeenCalledWith(['two', 'three'], Date.parse(first))
    expect(chats.value[0]).toBe(other)
    expect(chats.value[1]?.turns).toStrictEqual([
      known,
      {
        messageId: 'undone',
        text: 'Reply',
        isMine: false,
        run: 'two',
        changes: [{ path: 'New.md' }],
      },
      { ...fresh, run: 'three', undo: { isOffered: false } },
    ])
  })

  it('keeps the active chat when the original chat is absent', async () => {
    const other = createChat('other', [{ isMine: false, text: 'Reply', messageId: 'answer' }])
    const chats = shallowRef([other])
    const page = createPage([createMessage('answer', 'run')])
    const read = vi.fn(async (): Promise<RunReplies> => new Map([['run', { run: 'run' }]]))
    await restoreRuns(chats, page, read)
    expect(read).toHaveBeenCalledWith(['run'], Infinity)
    expect(chats.value[0]).toBe(other)
  })
})
