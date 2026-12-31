import { describe, expect, it } from 'vitest'
import { getChatDays, getChatMatches } from './chatList'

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

describe('getChatDays', () => {
  const now = new Date(2026, 3, 14, 12).getTime()
  const chat = (chatId: string, at: Date) => ({
    chatId,
    title: chatId,
    createdAt: at.toISOString(),
    lastMessageAt: at.toISOString(),
    lastModifiedAt: new Date(now).toISOString(),
    sourceRevision: 1,
  })

  it('names the local days of the last messages and includes the year for older chats', () => {
    const days = getChatDays(
      [
        chat('Seeds', new Date(2026, 3, 14, 10)),
        chat('Beans', new Date(2026, 3, 14, 0, 15)),
        chat('Soil', new Date(2026, 3, 13, 23, 45)),
        chat('Trees', new Date(2026, 3, 12, 8)),
        chat('Herbs', new Date(2025, 3, 12, 8)),
      ],
      now,
      'en-GB',
    )
    expect(days.map((day) => day.name)).toEqual([
      'Today',
      'Yesterday',
      expect.stringMatching(/^Sunday,? 12 April$/),
      expect.stringMatching(/^Saturday,? 12 April 2025$/),
    ])
    expect(days.map((day) => day.rows.map((row) => row.id))).toEqual([
      ['Seeds', 'Beans'],
      ['Soil'],
      ['Trees'],
      ['Herbs'],
    ])
  })

  it('uses the chosen locale for relative days', () => {
    const days = getChatDays(
      [chat('Seeds', new Date(now)), chat('Soil', new Date(2026, 3, 13))],
      now,
      'ru',
    )
    expect(days.map((day) => day.name)).toEqual(['Сегодня', 'Вчера'])
  })
})

describe('getChatMatches', () => {
  it('puts the chats found by their title before the messages found', () => {
    expect(getChatMatches([createHit(MESSAGE), createHit(CHAT)])).toMatchObject([
      { target: { chatId: CHAT } },
      { target: { chatId: CHAT, messageId: MESSAGE } },
    ])
  })
})
