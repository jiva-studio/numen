import { describe, expect, it } from 'vitest'
import { getChatMatches } from './chatList'

const CHAT = '11111111-1111-4111-8111-111111111111'
const MESSAGE = '22222222-2222-4222-8222-222222222222'

const createHit = (sourceId: string) => ({
  pluginId: 'test.history',
  collection: 'chats',
  groupId: CHAT,
  sourceId,
  title: 'Draft',
  at: '',
  excerpt: [],
})

describe('getChatMatches', () => {
  it('puts the chats found by their title before the messages found', () => {
    expect(getChatMatches([createHit(MESSAGE), createHit(CHAT)])).toMatchObject([
      { target: { chatId: CHAT } },
      { target: { chatId: CHAT, messageId: MESSAGE } },
    ])
  })
})
