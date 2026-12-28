/**
 * The wire's memory of a card model file between vault responses.
 *
 * These tests cover that memory: a file the vault reports nothing new about
 * keeps the result of its last read or write, and a file that moved past the
 * tab keeps a record of it.
 */
import { describe, expect, it, vi } from 'vitest'
import { asFailure, asValue } from '@numen/plugin-sdk'
import { t } from '../../../lib/t'
import { getErrorWords } from '../../../lib/wire/errors'
import { NOTHING } from './answer'
import { createCardModelState, createCardModelWire } from './wire'
import type { Cards, DeckProblem, VaultCardModel } from '../../../types'

type FieldRenameResult = Awaited<ReturnType<Cards['renameField']>>
type RenamedField = Extract<FieldRenameResult, { ok: true }>['value']

const cardModel = (overrides: Partial<VaultCardModel> = {}): VaultCardModel => ({
  path: 'Word.md',
  title: 'Word',
  fields: ['Front', 'Back'],
  preamble: '',
  templates: [{ name: 'Reading', preamble: '', front: '{{Front}}', back: '{{Back}}' }],
  tail: '',
  problems: [],
  ...overrides,
})

/** One thing wrong with a card model, in the shape the vault names it. */
const problem: DeckProblem = {
  kind: 'fieldNotRenamed',
  card: null,
  template: null,
  field: 'Front',
  text: 'Front',
}

const vault = () => ({
  cardModels: vi.fn(),
  createDeck: vi.fn(),
  createCardModel: vi.fn(),
  renameField: vi.fn(),
  readDeck: vi.fn(),
  writeDeck: vi.fn(),
  readCardModel: vi.fn(),
  writeCardModel: vi.fn(),
})

const createWire = (cards: ReturnType<typeof vault>) => {
  const messages: { text: string; how: string | undefined }[] = []
  const state = createCardModelState()
  const wire = createCardModelWire(cards as unknown as Cards, state, (text, how) => {
    messages.push({ text, how })
  })
  return { wire, state, messages }
}

describe('reading a card model', () => {
  it('arrives back as the body the tab is dirty against', async () => {
    const cards = vault()
    cards.readCardModel.mockResolvedValue(
      asValue({ cardModel: cardModel(), at: '12:7:ab 34 Word.md' }),
    )
    const { wire, state } = createWire(cards)

    const answer = await wire.read('Word.md')

    expect(answer.ok && answer.value.at).toBe('12:7:ab 34 Word.md')
    expect(JSON.parse(answer.ok ? answer.value.body : '{}').fields).toEqual(['Front', 'Back'])
    expect(state.getTitle('Word.md')).toBe('Word')
  })

  it('carries no body at all where the read failed', async () => {
    const cards = vault()
    cards.readCardModel.mockResolvedValue(asFailure('notACardModel'))
    const { wire, state } = createWire(cards)

    expect(await wire.read('Notes.md')).toEqual(asFailure('notACardModel'))
    expect(state.getProblems('Notes.md')).toEqual([])
    expect(state.getTitle('Notes.md')).toBeUndefined()
  })

  it('is recorded as no failure of the file where the file moved past the tab', async () => {
    const cards = vault()
    cards.readCardModel.mockResolvedValue(asFailure('changed'))
    const { wire } = createWire(cards)

    expect(await wire.read('Notes.md')).toEqual(asFailure('notACardModel'))
  })

  it('leaves a failed read with no file to name in a later rename', async () => {
    const cards = vault()
    cards.readCardModel.mockResolvedValue(asFailure('notFound'))
    cards.renameField.mockResolvedValue(asValue({ decks: [], cards: 0, notWritten: [], at: '' }))
    const { wire } = createWire(cards)
    await wire.read('Word.md')

    await wire.renameField('Word.md', { from: 'Front', to: 'Template' }, vi.fn())

    expect(cards.renameField).toHaveBeenCalledWith(
      'Word.md',
      { from: 'Front', to: 'Template' },
      null,
    )
  })

  it('holds what is wrong with the file the vault named', async () => {
    const cards = vault()
    cards.readCardModel.mockResolvedValue(
      asValue({ cardModel: cardModel({ problems: [problem] }), at: '' }),
    )
    const { wire, state } = createWire(cards)

    await wire.read('Word.md')

    expect(state.getProblems('Word.md')).toEqual([problem])
  })
})

describe('writing a card model', () => {
  it('sends the fields and the templates the body holds, under the file the tab read', async () => {
    const cards = vault()
    cards.readCardModel.mockResolvedValue(
      asValue({ cardModel: cardModel(), at: '12:7:ab 34 Word.md' }),
    )
    cards.writeCardModel.mockResolvedValue(asValue({ at: '56 78 Word.md' }))
    const { wire } = createWire(cards)

    const readItem = await wire.read('Word.md')
    const body = readItem.ok ? readItem.value.body : ''
    const answer = await wire.write('Word.md', body, { prose: body, stat: '12:7:ab 34 Word.md' })

    expect(cards.writeCardModel).toHaveBeenCalledWith(
      'Word.md',
      {
        fields: ['Front', 'Back'],
        preamble: '',
        templates: [{ name: 'Reading', preamble: '', front: '{{Front}}', back: '{{Back}}' }],
        tail: '',
      },
      '12:7:ab 34 Word.md',
    )
    expect(answer).toEqual(asValue({ body: '', at: '56 78 Word.md' }))
  })

  it('names no file where the tab read none, and nothing where the body is empty', async () => {
    const cards = vault()
    cards.writeCardModel.mockResolvedValue(asValue({ at: '' }))
    const { wire } = createWire(cards)

    await wire.write('Word.md', '')

    expect(cards.writeCardModel).toHaveBeenCalledWith(
      'Word.md',
      { fields: [], preamble: '', templates: [], tail: '' },
      null,
    )
  })

  it('keeps the file it last knew where the write failed', async () => {
    const cards = vault()
    cards.readCardModel.mockResolvedValue(
      asValue({ cardModel: cardModel(), at: '12:7:ab 34 Word.md' }),
    )
    cards.writeCardModel.mockResolvedValue(asFailure('unreadable'))
    cards.renameField.mockResolvedValue(asFailure('unreadable'))
    const { wire } = createWire(cards)

    await wire.read('Word.md')
    await wire.write('Word.md', '')
    await wire.renameField('Word.md', { from: 'Front', to: 'Template' }, vi.fn())

    expect(cards.renameField).toHaveBeenCalledWith(
      'Word.md',
      { from: 'Front', to: 'Template' },
      '12:7:ab 34 Word.md',
    )
  })
})

describe('what is shown for a fault', () => {
  it('is nothing at all where there is no fault', () => {
    const { state } = createWire(vault())

    expect(state.getErrorMessage('Word.md', null)).toBe('')
  })

  it('says the vault was out of reach where neither a read nor a write failed', () => {
    const { state } = createWire(vault())

    expect(state.getErrorMessage('Word.md', 'unreadable')).toBe(t('file.unreachable'))
  })

  it('says the note is no card model where the read failed for that', async () => {
    const cards = vault()
    cards.readCardModel.mockResolvedValue(asFailure('notACardModel'))
    const { wire, state } = createWire(cards)

    await wire.read('Notes.md')

    expect(state.getErrorMessage('Notes.md', 'notACardModel')).toBe(t('cardModel.notACardModel'))
  })

  it('says the file could not be read where the read failed for anything else', async () => {
    const cards = vault()
    cards.readCardModel.mockResolvedValue(asFailure('notFound'))
    const { wire, state } = createWire(cards)

    await wire.read('Notes.md')

    expect(state.getErrorMessage('Notes.md', 'notFound')).toBe(t('file.notRead'))
  })

  it('says the file was not saved where the write failed for anything else', async () => {
    const cards = vault()
    cards.writeCardModel.mockResolvedValue(asFailure('unreadable'))
    const { wire, state } = createWire(cards)

    await wire.write('Word.md', '')

    expect(state.getErrorMessage('Word.md', 'unreadable')).toBe(t('file.notSaved'))
  })

  it('says the note is no card model where the write failed for that', async () => {
    const cards = vault()
    cards.writeCardModel.mockResolvedValue(asFailure('notACardModel'))
    const { wire, state } = createWire(cards)

    await wire.write('Notes.md', '')

    expect(state.getErrorMessage('Notes.md', 'notACardModel')).toBe(t('cardModel.notACardModel'))
  })
})

describe('renaming a field', () => {
  /** What the vault answered a rename with, or the rejection instead. */
  const getRenameAnswer = (overrides: Partial<RenamedField> = {}): FieldRenameResult =>
    asValue({ decks: [], cards: 0, notWritten: [], at: '', ...overrides })

  it('asks the vault for nothing where the name is unchanged or empty', async () => {
    const cards = vault()
    const { wire } = createWire(cards)
    const changed = vi.fn()

    await wire.renameField('Word.md', { from: 'Front', to: '' }, changed)
    await wire.renameField('Word.md', { from: 'Front', to: 'Front' }, changed)

    expect(cards.renameField).not.toHaveBeenCalled()
    expect(changed).not.toHaveBeenCalled()
  })

  it('names the file the tab read, and nothing where it read none', async () => {
    const cards = vault()
    cards.renameField.mockResolvedValue(getRenameAnswer())
    const { wire } = createWire(cards)

    await wire.renameField('Word.md', { from: 'Front', to: 'Template' }, vi.fn())

    expect(cards.renameField).toHaveBeenCalledWith(
      'Word.md',
      { from: 'Front', to: 'Template' },
      null,
    )
  })

  it('counts the cards it reached and names the decks it did not', async () => {
    const cards = vault()
    cards.renameField.mockResolvedValue(
      getRenameAnswer({
        decks: ['Words.md'],
        cards: 3,
        notWritten: [{ path: 'Old.md', text: '' }],
      }),
    )
    const { wire, messages } = createWire(cards)
    const changed = vi.fn()

    await wire.renameField('Word.md', { from: 'Front', to: 'Template' }, changed)

    expect(messages).toEqual([
      { text: t('cardModel.renamed', { cards: 3, decks: 1 }), how: undefined },
      { text: t('cardModel.notWritten', { paths: 'Old.md' }), how: 'error' },
    ])
    expect(changed).toHaveBeenCalledWith(['Word.md'])
  })

  it('says nothing where the rename reached no card and missed no deck', async () => {
    const cards = vault()
    cards.renameField.mockResolvedValue(getRenameAnswer())
    const { wire, messages } = createWire(cards)

    await wire.renameField('Word.md', { from: 'Front', to: 'Template' }, vi.fn())

    expect(messages).toEqual([])
  })

  it('carries the rejection in the words the window shows', async () => {
    const cards = vault()
    cards.renameField.mockResolvedValue(asFailure('unreadable'))
    const { wire, messages } = createWire(cards)
    const changed = vi.fn()

    await wire.renameField('Word.md', { from: 'Front', to: 'Template' }, changed)

    expect(messages).toEqual([{ text: getErrorWords('unreadable'), how: 'error' }])
    expect(changed).not.toHaveBeenCalled()
  })

  it('says the file moved past what the tab read, and reads it again', async () => {
    const cards = vault()
    cards.renameField.mockResolvedValue(asFailure('changed'))
    const { wire, messages } = createWire(cards)
    const changed = vi.fn()

    await wire.renameField('Word.md', { from: 'Front', to: 'Template' }, changed)

    expect(messages).toEqual([{ text: t('cardModel.notRenamed'), how: 'error' }])
    expect(changed).toHaveBeenCalledWith(['Word.md'])
  })

  it('writes no message at all where the wire was given nowhere to write one', async () => {
    const cards = vault()
    cards.renameField.mockResolvedValue(asFailure('unreadable'))
    const wire = createCardModelWire(cards as unknown as Cards, createCardModelState())

    await expect(
      wire.renameField('Word.md', { from: 'Front', to: 'Template' }, vi.fn()),
    ).resolves.toBeUndefined()
  })
})

describe('what the window remembers of a file', () => {
  it('is nothing where the vault has returned nothing about it', () => {
    const { state } = createWire(vault())

    expect(state.getProblems('Word.md')).toEqual(NOTHING.problems)
    expect(state.getTitle('Word.md')).toBeUndefined()
  })

  it('is release when the last tab on it closes', async () => {
    const cards = vault()
    cards.readCardModel.mockResolvedValue(
      asValue({ cardModel: cardModel({ problems: [problem] }), at: '' }),
    )
    const { wire, state } = createWire(cards)
    await wire.read('Word.md')

    state.forget('Word.md', true)
    expect(state.getProblems('Word.md')).toEqual([problem])

    state.forget('Word.md', false)
    expect(state.getProblems('Word.md')).toEqual([])
    expect(state.getTitle('Word.md')).toBeUndefined()
  })

  it('follows the file where it moved, and leaves nothing behind', async () => {
    const cards = vault()
    cards.readCardModel.mockResolvedValue(
      asValue({ cardModel: cardModel({ problems: [problem] }), at: '' }),
    )
    const { wire, state } = createWire(cards)
    await wire.read('Word.md')

    state.movePaths([
      { from: 'Word.md', to: 'Root.md' },
      { from: 'Gone.md', to: 'Still.md' },
    ])

    expect(state.getProblems('Root.md')).toEqual([problem])
    expect(state.getTitle('Root.md')).toBe('Word')
    expect(state.getProblems('Word.md')).toEqual([])
    expect(state.getTitle('Still.md')).toBeUndefined()
    expect(state.getTitle('Word.md')).toBeUndefined()
  })

  it('leaves the transcript of the file moved onto where the one moved from was never read', async () => {
    const cards = vault()
    cards.readCardModel.mockResolvedValue(
      asValue({ cardModel: cardModel({ problems: [problem] }), at: '' }),
    )
    const { wire, state } = createWire(cards)
    await wire.read('Still.md')

    state.movePaths([{ from: 'Gone.md', to: 'Still.md' }])

    expect(state.getProblems('Still.md')).toEqual([problem])
    expect(state.getTitle('Still.md')).toBe('Word')
  })

  it('takes a title the tab read out of the file itself', () => {
    const { state } = createWire(vault())

    state.setTitle('Word.md', 'Root')

    expect(state.getTitle('Word.md')).toBe('Root')
  })
})
