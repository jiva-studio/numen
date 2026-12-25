import { describe, expect, it } from 'vitest'
import { createSavedConversation, parseSavedConversation } from './saved'

describe('the conversation an agent tab saves', () => {
  it('keeps the question and the settled prompts and responses', () => {
    const saved = createSavedConversation('and then?', [
      { id: '1', voice: 'prompt', text: 'What is a heron?' },
      { id: '2', voice: 'doing', text: 'Reading Birds.md' },
      { id: '3', voice: 'response', text: 'A wading bird.' },
      { id: '4', voice: 'response', text: 'It', state: 'arriving' },
    ])

    expect(saved).toStrictEqual({
      question: 'and then?',
      turns: [
        { id: '1', voice: 'prompt', text: 'What is a heron?' },
        { id: '3', voice: 'response', text: 'A wading bird.' },
      ],
      model: null,
    })
  })

  it('keeps which question was not answered', () => {
    const turns = [{ id: '1', voice: 'prompt', text: 'Why?', isUnanswered: true }] as const

    expect(parseSavedConversation(createSavedConversation('', turns)).turns).toEqual(turns)
  })

  it('reads back as saved, and as empty where the value is no saved conversation', () => {
    const saved = createSavedConversation(
      'follow-up?',
      [{ id: '1', voice: 'prompt', text: 'Why?' }],
      {
        connectionId: 'c-lantern',
        modelId: 'c-meadow|clover',
        reasoningId: 'high',
      },
    )

    expect(parseSavedConversation(JSON.parse(JSON.stringify(saved)))).toStrictEqual(saved)
    expect(parseSavedConversation(undefined)).toStrictEqual({
      question: '',
      turns: [],
      model: null,
    })
    expect(parseSavedConversation(null)).toStrictEqual({
      question: '',
      turns: [],
      model: null,
    })
    expect(
      parseSavedConversation({
        question: 42,
        turns: [
          null,
          ['not-an-object'],
          { id: 1, text: 'valid', voice: 'prompt' },
          { id: '2', text: 99, voice: 'prompt' },
          { id: '3', text: 'valid', voice: 'doing' },
          { id: '4', text: 'kept', voice: 'response' },
        ],
        model: { connectionId: '', modelId: 'm1' },
      }),
    ).toStrictEqual({
      question: '',
      turns: [{ id: '4', text: 'kept', voice: 'response' }],
      model: null,
    })
    expect(parseSavedConversation({ model: { connectionId: 7, modelId: 'm1' } }).model).toBeNull()
    expect(parseSavedConversation({ model: { connectionId: 'c1', modelId: 7 } }).model).toBeNull()
  })
})
