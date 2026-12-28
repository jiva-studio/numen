/**
 * The deck a tab hands the window to save: how it is read and written, and what the tab makes of the
 * versions the vault answers.
 */
import { describe, expect, it } from 'vitest'
import { asFailure, asValue } from '@numen/plugin-sdk'
import { loadFile, writeFile } from '../../../fixtures/bufferRecorder'
import type { DeckTabState } from '../../../lib/tabs'
import type { DeckProblem, VaultCard } from '../../../types'
import { t } from '../../../lib/t'
import {
  CARDS,
  getCardName,
  getGivenCardId,
  openDeck,
  openUnreadDeck,
} from '../../fixtures/deckTab'

const VICUNA: VaultCard = {
  cardId: 'w9s5jd2b1k',
  sectionIndex: null,
  heading: 'Vicuña',
  cardModelLink: 'Animal',
  cardModelPath: 'Animal.md',
  preamble: '',
  values: [{ field: 'Name', text: 'Vicuña' }],
}

const withoutCardModel: DeckProblem = {
  kind: 'cardWithoutACardModel',
  card: 1,
  template: null,
  field: '',
  text: 'a card under no card model',
}

const addCard = (tab: DeckTabState, name: string): void =>
  tab.actions.addCard('Animal', [{ field: 'Name', text: name }], null)

const getCardNames = (tab: DeckTabState) => tab.data.deck.value.cards.map(getCardName)

const getTabSnapshot = (tab: DeckTabState) => ({
  deck: tab.data.deck.value,
  deckCards: tab.data.deckCards.value,
  cardModels: tab.data.cardModels.value,
  marks: tab.data.marks.value,
})

describe('a deck read for the first time', () => {
  it('shows the cards and takes edits', async () => {
    const { tab } = await openDeck()

    expect(getCardNames(tab)).toStrictEqual(['Llama', 'Alpaca'])
    expect(tab.data.isRead.value).toBe(true)
  })

  it('shows an empty deck, which takes edits', async () => {
    const { tab } = await openDeck({ cards: [] })

    expect(tab.data.deck.value.cards).toStrictEqual([])
    expect(tab.data.isRead.value).toBe(true)
  })

  it('takes no edit before that', async () => {
    const { tab, buffer } = await openUnreadDeck()

    addCard(tab, 'Vicuña')

    expect(tab.data.isRead.value).toBe(false)
    expect(tab.data.deck.value.cards).toStrictEqual([])
    expect(buffer.requests).toStrictEqual([])
  })

  it('is an error where the file is missing, and not a new deck', async () => {
    const { tab, buffer } = await openUnreadDeck({ error: 'notFound' })

    expect(await loadFile(buffer)).toStrictEqual(asFailure('unreadable'))
    buffer.setState({ status: 'stuck', error: 'unreadable' })

    expect(tab.data.isRead.value).toBe(false)
    expect(tab.data.errorMessage.value).toBe(t('file.notRead'))
  })

  it.each([
    ['deckTooLarge', 'tooLarge', t('deck.tooLarge', { bytes: 8388608 })],
    ['notADeck', 'notADeck', t('deck.notADeck')],
    ['unreadable', 'unreadable', t('file.notRead')],
  ] as const)('says why it failed where the vault answers %s', async (code, error, message) => {
    const { tab, buffer } = await openUnreadDeck({ error: code, bound: 8388608 })

    expect(await loadFile(buffer)).toStrictEqual(asFailure(error))
    buffer.setState({ status: 'stuck', error })

    expect(tab.data.errorMessage.value).toBe(message)
    expect(tab.data.marks.value.whole).toStrictEqual([])
  })

  it('says that the vault is out of reach where it answers nothing', async () => {
    const { tab, buffer } = await openUnreadDeck({ isUnreachable: true })

    await expect(loadFile(buffer)).rejects.toThrow('out of reach')
    buffer.setState({ status: 'stuck', error: 'unreachable' })

    expect(tab.data.errorMessage.value).toBe(t('file.unreachable'))
  })
})

describe('a deck written', () => {
  it('reaches the vault with its cards and sections, over the version the window gives', async () => {
    const { tab, buffer, written, wrote, observed } = await openDeck()
    addCard(tab, 'Vicuña')
    tab.actions.addSection('Roots')

    await writeFile(buffer, 'version 1')

    expect(written).toStrictEqual(['Animals.md Llama, Alpaca, Vicuña'])
    expect(wrote()[0]?.sections).toStrictEqual([{ name: 'Roots', preamble: '' }])
    expect(wrote()[0]?.cards[0]).toMatchObject({ cardId: 'k7m2xq9fzp', heading: 'Llama' })
    expect(observed).toStrictEqual(['version 1'])
  })

  it('makes the file where the window gives no version', async () => {
    const { buffer, observed } = await openDeck()

    await writeFile(buffer)

    expect(observed).toStrictEqual([null])
  })

  it('answers the version of the file written', async () => {
    const { buffer } = await openDeck()

    expect(await writeFile(buffer, 'version 1')).toStrictEqual(asValue('version 2'))
  })

  it.each([
    ['deckTooLarge', 'tooLarge', t('deck.tooLarge', { bytes: 10 })],
    ['notFound', 'notFound', t('file.notSaved')],
    ['changed', 'changed', t('file.notSaved')],
    ['bodyUnwritable', 'bodyUnwritable', t('file.notSaved')],
  ] as const)('says why it failed where the vault answers %s', async (code, error, message) => {
    const { tab, buffer } = await openDeck({ wrote: code, bound: 10 })
    addCard(tab, 'Vicuña')

    expect(await writeFile(buffer, 'version 1')).toStrictEqual(asFailure(error))
    buffer.setState({ status: 'stuck', error })

    expect(tab.data.errorMessage.value).toBe(message)
    expect(getCardNames(tab)).toStrictEqual(['Llama', 'Alpaca', 'Vicuña'])
  })

  it('says that the vault is out of reach where it answers nothing, whatever it answered before', async () => {
    const { tab, buffer, core } = await openDeck({ wrote: 'unreadable' })
    await writeFile(buffer, 'version 1')
    core.writeDeck = async () => {
      throw new Error('out of reach')
    }

    await expect(writeFile(buffer, 'version 1')).rejects.toThrow('out of reach')
    buffer.setState({ status: 'stuck', error: 'unreachable' })

    expect(tab.data.errorMessage.value).toBe(t('file.unreachable'))
  })
})

describe('a card made in the tab', () => {
  it('has the card id the vault gave it once the deck is written', async () => {
    const { tab, buffer } = await openDeck()
    addCard(tab, 'Vicuña')
    const drawnId = tab.data.deck.value.cards[2]?.id

    await writeFile(buffer, 'version 1')

    expect(tab.data.deck.value.cards[2]).toMatchObject({ id: drawnId, cardId: getGivenCardId(2) })
  })

  it('is written under that card id next, also in a text taken before the answer', async () => {
    const { tab, buffer, wrote } = await openDeck()
    addCard(tab, 'Vicuña')
    const textBeforeAnswer = buffer.editor.getText()
    await writeFile(buffer, 'version 1')

    await writeFile(buffer, 'version 2')
    await buffer.editor.write('Animals.md', textBeforeAnswer, null)

    expect(wrote().map((deck) => deck.cards[2]?.cardId)).toStrictEqual([
      '',
      getGivenCardId(2),
      getGivenCardId(2),
    ])
  })

  it('keeps what was typed into it while the deck was written', async () => {
    const { tab, buffer, core } = await openDeck()
    addCard(tab, 'Vic')
    const drawnId = tab.data.deck.value.cards[2]?.id ?? ''
    const { writeDeck } = core
    core.writeDeck = async (...request) => {
      const answer = await writeDeck(...request)
      tab.actions.writeCardField(drawnId, 'Name', 1, 'Vicuña')
      return answer
    }

    await writeFile(buffer, 'version 1')

    expect(tab.data.deck.value.cards[2]).toMatchObject({
      id: drawnId,
      cardId: getGivenCardId(2),
      values: [{ field: 'Name', text: 'Vicuña' }],
    })
  })

  it('gets its card id at the next write where the vault could not be read after the first', async () => {
    const answers = { isUnreachable: false }
    const { tab, buffer, wrote } = await openDeck(answers)
    addCard(tab, 'Vicuña')
    answers.isUnreachable = true
    await writeFile(buffer, 'version 1')
    expect(tab.data.deck.value.cards[2]?.cardId).toBe('')
    answers.isUnreachable = false

    await writeFile(buffer, 'version 2')

    expect(wrote()[1]?.cards[2]?.cardId).toBe(getGivenCardId(2))
  })

  it('has the card id of a write that got no answer once the file is read', async () => {
    const { tab, buffer, core, wrote } = await openDeck()
    const { writeDeck } = core
    core.writeDeck = async (...request) => {
      await writeDeck(...request)
      core.writeDeck = writeDeck
      throw new Error('no answer')
    }
    addCard(tab, 'Vicuña')
    const sent = buffer.editor.getText()
    await expect(writeFile(buffer, 'version 1')).rejects.toThrow('no answer')

    const found = await buffer.editor.read('Animals.md')
    expect(found.ok && buffer.editor.isSameText(found.value.text, sent)).toBe(true)
    await writeFile(buffer, 'version 2')

    expect(wrote()[1]?.cards[2]?.cardId).toBe(getGivenCardId(2))
  })

  it('takes no card id from a file another program changed since', async () => {
    const { tab, buffer, core, setCards } = await openDeck()
    addCard(tab, 'Vicuña')
    const { writeDeck } = core
    core.writeDeck = async (...request) => {
      const answer = await writeDeck(...request)
      setCards([CARDS[0]!, VICUNA, CARDS[1]!])
      return answer
    }

    await writeFile(buffer, 'version 1')

    expect(tab.data.deck.value.cards[2]?.cardId).toBe('')
  })
})

describe('whether the text found is the text sent', () => {
  it('is not so where a card reads otherwise', async () => {
    const { tab, buffer } = await openDeck()
    const sent = buffer.editor.getText()

    tab.actions.writeCardField('k7m2xq9fzp', 'Name', 1, 'Guanaco')

    expect(buffer.editor.isSameText(buffer.editor.getText(), sent)).toBe(false)
  })
})

describe('a deck read again', () => {
  it('leaves what the grid draws standing where the file did not change', async () => {
    const { tab, buffer } = await openDeck({ problems: [withoutCardModel] })
    const was = getTabSnapshot(tab)

    await loadFile(buffer)

    // Each of them the same thing, and not merely a thing that reads the same:
    // a card under the keyboard is redrawn by anything else.
    const now = getTabSnapshot(tab)
    expect(now.deck).toBe(was.deck)
    expect(now.deckCards).toBe(was.deckCards)
    expect(now.cardModels).toBe(was.cardModels)
    expect(now.marks).toBe(was.marks)
  })

  it('answers the text written, with the spaces at the end of a value the file has not', async () => {
    const { tab, buffer } = await openDeck()
    tab.actions.writeCardField('k7m2xq9fzp', 'Name', 1, 'Lama ')
    await writeFile(buffer, 'version 1')

    await loadFile(buffer)

    expect(tab.data.deck.value.cards[0]?.values[0]?.text).toBe('Lama ')
  })

  it('draws the file where it was written from somewhere else', async () => {
    const { tab, buffer, setCards } = await openDeck()
    setCards([VICUNA])

    await loadFile(buffer)

    expect(tab.data.deckCards.value.map((card) => card.id)).toStrictEqual(['w9s5jd2b1k'])
  })

  it('updates the heading of a card and keeps its identity', async () => {
    const { tab, buffer, setCards } = await openDeck()
    const drawnId = tab.data.deck.value.cards[0]?.id
    setCards(CARDS.map((card, at) => (at === 0 ? { ...card, heading: 'Llama and yak' } : card)))

    await loadFile(buffer)

    expect(tab.data.deck.value.cards[0]).toMatchObject({ id: drawnId, heading: 'Llama and yak' })
  })

  it('takes where the card model of a card is filed now, the text being the same', async () => {
    const answers = { cards: CARDS.map((card) => ({ ...card, cardModelPath: '' })) }
    const { tab, buffer, core } = await openDeck(answers)
    const { readDeck } = core
    core.readDeck = async (path) => {
      const answer = await readDeck(path)
      if (!answer.ok) return answer
      const { deck, at } = answer.value
      const cards = deck.cards.map((card) => ({ ...card, cardModelPath: 'Animal.md' }))
      return { ok: true, value: { deck: { ...deck, cards }, at } }
    }

    await loadFile(buffer)

    expect(tab.data.deckCards.value[0]?.cardModel).toBe('Animal')
  })

  it('keeps a card made in the tab, and its section, where a card was added to the file', async () => {
    const { tab, buffer, setCards } = await openDeck({
      sections: [{ name: 'Roots', preamble: '' }],
    })
    addCard(tab, 'Guanaco')
    await writeFile(buffer, 'version 1')
    const { cards, sections } = tab.data.deck.value
    const written = { ...VICUNA, cardId: getGivenCardId(2), values: [{ field: 'Name', text: 'G' }] }
    setCards([written, VICUNA, ...CARDS])

    await loadFile(buffer)

    const made = cards.find((card) => card.cardId === getGivenCardId(2))
    expect(tab.data.deck.value.cards[0]).toMatchObject({
      id: made?.id,
      values: [{ field: 'Name', text: 'G' }],
    })
    expect(tab.data.deck.value.sections[0]?.id).toBe(sections[0]?.id)
  })

  it('answers that the file is gone, and says nothing of it as an error', async () => {
    const answers: Parameters<typeof openDeck>[0] = {}
    const { tab, buffer } = await openDeck(answers)
    answers.error = 'notFound'

    expect(await loadFile(buffer)).toStrictEqual(asFailure('notFound'))
    buffer.setState({ status: 'gone' })

    expect(tab.data.errorMessage.value).toBe('')
    expect(getCardNames(tab)).toStrictEqual(['Llama', 'Alpaca'])
  })
})

describe('the text the window puts back', () => {
  it('is the deck last saved, with the card ids the vault gave since', async () => {
    const { tab, buffer } = await openDeck()
    addCard(tab, 'Vicuña')
    const saved = buffer.editor.getText()
    await writeFile(buffer, 'version 1')
    tab.actions.removeCard('k7m2xq9fzp')

    buffer.editor.replaceText(saved)

    expect(getCardNames(tab)).toStrictEqual(['Llama', 'Alpaca', 'Vicuña'])
    expect(tab.data.deck.value.cards[2]?.cardId).toBe(getGivenCardId(2))
  })

  it('waits while the person is in the middle of a change', async () => {
    const { tab, buffer } = await openDeck()
    expect(buffer.editor.canReplaceText()).toBe(true)

    tab.file.setChanging(true)
    expect(buffer.editor.canReplaceText()).toBe(false)

    tab.file.setChanging(false)
    expect(buffer.editor.canReplaceText()).toBe(true)
  })
})

describe('what is wrong with a deck', () => {
  it('remains against the card it was read against, and against no other', async () => {
    const { tab } = await openDeck({ problems: [withoutCardModel] })

    const [first, second] = tab.data.deck.value.cards
    expect(tab.data.marks.value.at.get(second?.id ?? '')).toStrictEqual([withoutCardModel.text])
    expect(tab.data.marks.value.at.has(first?.id ?? '')).toBe(false)
  })

  it('remains against the file where it names a template, since a deck draws none', async () => {
    const problem = { ...withoutCardModel, card: null, template: 0 }
    const { tab } = await openDeck({ problems: [problem] })

    expect(tab.data.marks.value.whole).toStrictEqual([problem.text])
    expect(tab.data.marks.value.at.size).toBe(0)
  })

  it('is replaced by the next problems the vault reports', async () => {
    const answers = { problems: [withoutCardModel] }
    const { tab, buffer } = await openDeck(answers)
    answers.problems = [{ ...withoutCardModel, text: 'another problem' }]

    await loadFile(buffer)

    const second = tab.data.deck.value.cards[1]?.id ?? ''
    expect(tab.data.marks.value.at.get(second)).toStrictEqual(['another problem'])
  })

  it('is nothing at all where the vault reported none', async () => {
    const { tab } = await openDeck()

    expect(tab.data.marks.value.at.size).toBe(0)
    expect(tab.data.marks.value.whole).toStrictEqual([])
  })
})
