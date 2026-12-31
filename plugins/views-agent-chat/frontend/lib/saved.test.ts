import { describe, expect, it } from 'vitest'
import { parseSavedConversation } from './saved'

describe('the conversation an agent tab saves', () => {
  it('reads the chat, the draft and the chosen model', () => {
    const saved = {
      chatId: 'a0bc98ef-5049-4a38-8ce4-67c774afa801',
      isArchived: true,
      question: 'follow-up?',
      model: { connectionId: 'c-lantern', modelId: 'c-meadow|clover', reasoningId: 'high' },
    }

    expect(parseSavedConversation(saved)).toStrictEqual(saved)
  })

  it('reads as empty where the value is no saved conversation, and takes no turns from it', () => {
    const empty = { question: '', model: null }

    expect(parseSavedConversation(undefined)).toStrictEqual(empty)
    expect(parseSavedConversation(null)).toStrictEqual(empty)
    expect(
      parseSavedConversation({
        question: 42,
        turns: [{ id: '4', text: 'earlier', voice: 'response' }],
        model: { connectionId: '', modelId: 'm1' },
      }),
    ).toStrictEqual(empty)
    expect(parseSavedConversation({ model: { connectionId: 7, modelId: 'm1' } }).model).toBeNull()
    expect(parseSavedConversation({ model: { connectionId: 'c1', modelId: 7 } }).model).toBeNull()
  })

  it('keeps an active chat and its model without a reasoning option', () => {
    const model = { connectionId: 'c1', modelId: 'm1' }
    expect(parseSavedConversation({ chatId: 'chat', isArchived: false, model })).toStrictEqual({
      chatId: 'chat',
      isArchived: false,
      question: '',
      model,
    })
    expect(parseSavedConversation({ model: { ...model, reasoningId: 42 } }).model).toStrictEqual(
      model,
    )
  })
})
