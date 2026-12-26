import { describe, expect, it } from 'vitest'
import { createSavedConversation, parseSavedConversation } from './saved'

describe('the conversation an agent tab saves', () => {
  it('reads back as saved', () => {
    const saved = createSavedConversation('follow-up?', {
      connectionId: 'c-lantern',
      modelId: 'c-meadow|clover',
      reasoningId: 'high',
    })

    expect(parseSavedConversation(JSON.parse(JSON.stringify(saved)))).toStrictEqual(saved)
    expect(saved).not.toHaveProperty('turns')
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
})
