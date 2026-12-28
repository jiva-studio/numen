/**
 * The vault's decks and card models, read and written by the client the schema generates:
 * request payloads, wire deserialization, error mapping, and file stamps.
 */
import { describe, expect, it, vi } from 'vitest'
import { asFailure, asValue } from '@numen/plugin-sdk'
import { ErrorCode } from '../lib/wire/notes'

/** The requests as the transport serialized them. */
let requests: Record<string, unknown>[] = []

const replyWith = (answer: unknown) => {
  requests = []
  vi.stubGlobal(
    'fetch',
    vi.fn(async (_url: string, init: { body: string }) => {
      requests.push(JSON.parse(init.body))
      return new Response(JSON.stringify(answer), {
        headers: { 'content-type': 'application/json' },
      })
    }),
  )
}

const stampedAt = { path: 'Deck.md', size: 12, mtime: '34', hash: 'ab', version: '7' }
const carried = '12:7:ab 34 Deck.md'

const deckMessage = {
  path: 'Deck.md',
  title: 'Deck',
  preamble: 'about',
  cards: [],
  sections: [{ name: 'Physics', preamble: 'on motion', extra: 'dropped' }],
  tail: 'after',
  problems: [],
}

const cardModelMessage = {
  path: 'Word.md',
  title: 'Word',
  preamble: 'about',
  tail: 'after',
  fields: ['Front', 'Back'],
  templates: [{ name: 'Reading', preamble: 'p', front: '{{Front}}', back: '{{Back}}' }],
  problems: [],
}

const { cards } = await import('./cards')

describe('the card models of a vault', () => {
  it('are requested for up to the limit given and return how many the vault contains', async () => {
    replyWith({
      cardModels: [{ path: 'Word.md', title: 'Word', fields: ['Front', 'Back'] }],
      total: 3,
    })

    expect(await cards.cardModels(1)).toEqual({
      cardModels: [{ path: 'Word.md', title: 'Word', fields: ['Front', 'Back'] }],
      total: 3,
    })
    expect(requests[0]).toEqual({ limit: 1 })
  })

  it('are requested for up to no limit where none is given', async () => {
    replyWith({ cardModels: [], total: 0 })

    await cards.cardModels()

    expect(requests[0]).toEqual({ limit: 0 })
  })
})

describe('making a deck', () => {
  it('asks for the title in the folder and answers where it was filed', async () => {
    replyWith({ path: 'Decks/Words.md' })

    expect(await cards.createDeck('Words', 'Decks')).toEqual(asValue({ path: 'Decks/Words.md' }))
    expect(requests[0]).toEqual({ title: 'Words', path: 'Decks' })
  })

  it('carries the error in the words the window uses', async () => {
    replyWith({ ok: false, error: ErrorCode.ALREADY_EXISTS })

    expect(await cards.createDeck('Words', 'Decks')).toEqual(asFailure('alreadyExists'))
  })
})

describe('reading a deck', () => {
  it('asks for the path, carries every card and strips extra section fields, with the stamp as one string', async () => {
    replyWith({
      deck: {
        path: 'Deck.md',
        title: 'Deck',
        preamble: 'about this deck',
        cards: [
          {
            cardId: 'a1',
            sectionIndex: 0,
            heading: 'Entropy',
            cardModelLink: 'Word',
            cardModelPath: 'Word.md',
            preamble: 'a note',
            values: [{ field: 'Front', text: '<p>Entropy</p>' }],
          },
          {
            cardId: 'a2',
            heading: 'Order',
            cardModelLink: 'Word',
            cardModelPath: 'Word.md',
            preamble: '',
            values: [],
          },
        ],
        sections: [{ name: 'Physics', preamble: 'on motion', extra: 'dropped' }],
        tail: 'after',
        problems: [],
      },
      at: stampedAt,
      bound: 400,
    })

    const answer = await cards.readDeck('Deck.md')

    expect(requests[0]).toEqual({ path: 'Deck.md' })
    if (!answer.ok) throw new Error('the deck failed')
    expect(answer.value.deck.cards.map((one) => one.sectionIndex)).toEqual([0, null])
    expect(answer.value.deck.cards[0]?.values).toEqual([{ field: 'Front', text: '<p>Entropy</p>' }])
    expect(answer.value.deck.sections).toEqual([{ name: 'Physics', preamble: 'on motion' }])
    expect(answer.value.at).toBe(carried)
  })

  it('carries the empty string where the service stamped nothing', async () => {
    replyWith({ deck: deckMessage })

    const readItem = await cards.readDeck('Deck.md')

    expect(readItem.ok && readItem.value.at).toBe('')
  })

  it('fails in the service words even where a deck came with them', async () => {
    replyWith({ error: ErrorCode.NOT_FOUND, deck: deckMessage, bound: 400 })

    expect(await cards.readDeck('Deck.md')).toEqual(asFailure({ code: 'notFound', bound: 400 }))
  })

  it('fails in the service words where no deck came', async () => {
    replyWith({ error: ErrorCode.TOO_LARGE, bound: 900 })

    expect(await cards.readDeck('Deck.md')).toEqual(asFailure({ code: 'tooLarge', bound: 900 }))
  })

  it('is no deck where no deck and no error came', async () => {
    replyWith({ bound: 400 })

    expect(await cards.readDeck('Deck.md')).toEqual(asFailure({ code: 'notADeck', bound: 400 }))
  })

  it('is changed where the file moved past what was requested', async () => {
    replyWith({ error: ErrorCode.CONFLICT, bound: 400 })

    expect(await cards.readDeck('Deck.md')).toEqual(asFailure({ code: 'changed', bound: 400 }))
  })

  it('names what is wrong with it in the words the window uses', async () => {
    replyWith({
      deck: {
        path: 'Deck.md',
        title: 'Deck',
        preamble: '',
        cards: [],
        sections: [],
        tail: '',
        problems: [
          { kind: 'card_id_carried_twice', card: 2, field: '', text: 'a1' },
          { kind: 'card_without_a_card_model', field: 'Front', text: '' },
        ],
      },
    })

    const readItem = await cards.readDeck('Deck.md')
    expect(readItem.ok ? readItem.value.deck.problems : null).toEqual([
      { kind: 'cardIdCarriedTwice', card: 2, template: null, field: '', text: 'a1' },
      { kind: 'cardWithoutACardModel', card: null, template: null, field: 'Front', text: '' },
    ])
  })
})

describe('writing a deck', () => {
  const deck = {
    preamble: 'about',
    tail: 'after',
    cards: [
      {
        cardId: 'a1',
        sectionIndex: null,
        heading: 'Entropy',
        cardModelLink: 'Word',
        cardModelPath: 'Word.md',
        preamble: '',
        values: [],
      },
    ],
    sections: [{ name: 'Physics', preamble: 'on motion' }],
  }

  it('sends the parts of the deck and the file it was read from, and answers with the stamp', async () => {
    replyWith({ at: stampedAt, bound: 400 })

    expect(await cards.writeDeck('Deck.md', deck, carried)).toEqual(asValue({ at: carried }))
    expect(requests[0]).toEqual({
      path: 'Deck.md',
      preamble: 'about',
      cards: [
        { cardId: 'a1', heading: 'Entropy', cardModelLink: 'Word', preamble: '', values: [] },
      ],
      sections: [{ name: 'Physics', preamble: 'on motion' }],
      tail: 'after',
      baseline: stampedAt,
    })
  })

  it('sends back the text hash the file was read with', async () => {
    const at = { ...stampedAt, textHash: 'cd' }
    replyWith({ at, bound: 400 })

    expect(await cards.writeDeck('Deck.md', deck, '12:7:ab:cd 34 Deck.md')).toEqual(
      asValue({ at: '12:7:ab:cd 34 Deck.md' }),
    )
    expect(requests[0]?.baseline).toEqual(at)
  })

  it('names no file where the window read none', async () => {
    replyWith({})

    await cards.writeDeck('Deck.md', { preamble: '', tail: '', cards: [], sections: [] }, null)

    expect(requests[0]?.baseline).toBeUndefined()
  })

  it('answers with the empty string where the service stamped nothing', async () => {
    replyWith({})

    expect(await cards.writeDeck('Deck.md', deck, null)).toEqual(asValue({ at: '' }))
  })

  it('fails in the service words, with the bound', async () => {
    replyWith({ error: ErrorCode.DECK_TOO_LARGE, bound: 700 })

    expect(await cards.writeDeck('Deck.md', deck, null)).toEqual(
      asFailure({ code: 'deckTooLarge', bound: 700 }),
    )
  })

  it('says the file moved past what the window read', async () => {
    replyWith({ error: ErrorCode.CONFLICT })

    const answer = await cards.writeDeck(
      'Deck.md',
      { preamble: '', tail: '', cards: [], sections: [] },
      carried,
    )

    expect(answer.ok ? null : answer.error.code).toBe('changed')
  })
})

describe('making a card model', () => {
  it('asks for the title in the folder with its fields and answers where it was filed', async () => {
    replyWith({ path: 'Word.md' })

    expect(await cards.createCardModel('Word', 'Card models', ['Front', 'Back'])).toEqual(
      asValue({ path: 'Word.md' }),
    )
    expect(requests[0]).toEqual({
      title: 'Word',
      path: 'Card models',
      fields: ['Front', 'Back'],
    })
  })
})

describe('reading a card model', () => {
  it('asks for the path and arrives back with every template it shows a card through', async () => {
    replyWith({
      cardModel: cardModelMessage,
      at: { path: 'Word.md', size: 12, mtime: '34', hash: 'ab', version: '7' },
    })

    const answer = await cards.readCardModel('Word.md')

    expect(requests[0]).toEqual({ path: 'Word.md' })
    expect(answer.ok ? answer.value.cardModel.templates : null).toEqual([
      { name: 'Reading', preamble: 'p', front: '{{Front}}', back: '{{Back}}' },
    ])
  })

  it('carries the empty string where the service stamped nothing', async () => {
    replyWith({ cardModel: cardModelMessage })

    const readItem = await cards.readCardModel('Word.md')

    expect(readItem.ok && readItem.value.at).toBe('')
  })

  it('fails in the service words even where a card model came with them', async () => {
    replyWith({ error: ErrorCode.NOT_FOUND, cardModel: cardModelMessage })

    expect(await cards.readCardModel('Word.md')).toEqual(asFailure('notFound'))
  })

  it('fails in the service words where no card model came', async () => {
    replyWith({ error: ErrorCode.UNREADABLE })

    expect(await cards.readCardModel('Word.md')).toEqual(asFailure('unreadable'))
  })

  it('is changed where the file moved past what was requested, though a card model came', async () => {
    replyWith({ error: ErrorCode.CONFLICT, cardModel: cardModelMessage })

    expect(await cards.readCardModel('Word.md')).toEqual(asFailure('changed'))
  })

  it('is no card model where no card model and no error came', async () => {
    replyWith({})

    expect(await cards.readCardModel('Word.md')).toEqual(asFailure('notACardModel'))
  })
})

describe('writing a card model', () => {
  const cardModel = {
    fields: ['Front', 'Back'] as const,
    preamble: 'about',
    tail: 'after',
    templates: [{ name: 'Reading', preamble: 'p', front: '{{Front}}', back: '{{Back}}' }],
  }

  it('sends the fields, the templates and the file it was read from, and answers with the stamp', async () => {
    replyWith({ at: { path: 'Word.md', size: 12, mtime: '34', hash: 'ab', version: '7' } })

    const answer = await cards.writeCardModel('Word.md', cardModel, carried)

    expect(requests[0]).toEqual({
      path: 'Word.md',
      fields: ['Front', 'Back'],
      preamble: 'about',
      templates: [{ name: 'Reading', preamble: 'p', front: '{{Front}}', back: '{{Back}}' }],
      tail: 'after',
      baseline: stampedAt,
    })
    expect(answer).toEqual(asValue({ at: '12:7:ab 34 Word.md' }))
  })

  it('sends no file where none was read', async () => {
    replyWith({})

    await cards.writeCardModel('Word.md', { ...cardModel, fields: ['Front'] }, null)

    expect(requests[0]?.baseline).toBeUndefined()
  })

  it('answers with the empty string where the service stamped nothing', async () => {
    replyWith({})

    expect(
      await cards.writeCardModel('Word.md', { ...cardModel, fields: ['Front'] }, null),
    ).toEqual(asValue({ at: '' }))
  })

  it('fails in the service words', async () => {
    replyWith({ error: ErrorCode.ALREADY_EXISTS })

    expect(
      await cards.writeCardModel('Word.md', { ...cardModel, fields: ['Front'] }, null),
    ).toEqual(asFailure('alreadyExists'))
  })

  it('is changed where the file moved past what was read', async () => {
    replyWith({ error: ErrorCode.CONFLICT })

    expect(
      await cards.writeCardModel('Word.md', { ...cardModel, fields: ['Front'] }, carried),
    ).toEqual(asFailure('changed'))
  })
})

describe('renaming a field', () => {
  it('sends the path, both names and the file it was read from, and counts what it reached and names what it did not', async () => {
    replyWith({
      decks: ['Words.md', 'Roots.md'],
      cards: 12,
      notWritten: [{ path: 'Old.md', problem: { kind: 'field_not_renamed', text: 'Front' } }],
      at: { path: 'Word.md', size: 12, mtime: '34', hash: 'ab', version: '7' },
    })

    expect(await cards.renameField('Word.md', { from: 'Front', to: 'Template' }, carried)).toEqual(
      asValue({
        decks: ['Words.md', 'Roots.md'],
        cards: 12,
        notWritten: [{ path: 'Old.md', text: 'Front' }],
        at: '12:7:ab 34 Word.md',
      }),
    )
    expect(requests[0]).toEqual({
      path: 'Word.md',
      from: 'Front',
      to: 'Template',
      baseline: stampedAt,
    })
  })

  it('sends no file where none was read and leaves a deck it could not read carrying nothing to say', async () => {
    replyWith({ decks: [], cards: 0, notWritten: [{ path: 'Old.md' }] })

    const answer = await cards.renameField('Word.md', { from: 'Front', to: 'Template' }, null)

    expect(requests[0]).toEqual({ path: 'Word.md', from: 'Front', to: 'Template' })
    expect(answer.ok ? answer.value.notWritten : null).toEqual([{ path: 'Old.md', text: '' }])
  })

  it('answers with the empty string where the service stamped nothing', async () => {
    replyWith({ decks: [], cards: 0, notWritten: [] })

    const renameResult = await cards.renameField('Word.md', { from: 'Front', to: 'Template' }, null)

    expect(renameResult.ok && renameResult.value.at).toBe('')
  })

  it('fails in the service words', async () => {
    replyWith({ error: ErrorCode.NOT_FOUND })

    expect(await cards.renameField('Word.md', { from: 'Front', to: 'Template' }, null)).toEqual(
      asFailure('notFound'),
    )
  })

  it('is changed where the file moved past what was read', async () => {
    replyWith({ error: ErrorCode.CONFLICT })

    expect(await cards.renameField('Word.md', { from: 'Front', to: 'Template' }, carried)).toEqual(
      asFailure('changed'),
    )
  })
})
