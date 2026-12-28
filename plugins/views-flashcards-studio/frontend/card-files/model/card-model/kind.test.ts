/**
 * What a card model tab holds, tested without a screen: what it reads, what it
 * writes back, and where its problems are shown.
 */
import { describe, expect, it, vi } from 'vitest'
import { asFailure, asValue } from '@numen/plugin-sdk'
import { createMockTabWindow } from '@numen/plugin-sdk/testing'
import { CARD_MODEL, createCardModelTabs } from './kind'
import { createBufferRecorder, loadFile, writeFile } from '../../../fixtures/bufferRecorder'
import { t } from '../../../lib/t'
import { CardModelTab } from '../../../editor'
import type { Cards, CardsFailure, DeckProblem, ErrorCode, VaultTemplate } from '../../../types'
import type { CardModelTabState } from '../../../lib/tabs'

const settle = () => new Promise((isDone) => setTimeout(isDone, 0))

const TEMPLATES: readonly VaultTemplate[] = [
  { name: 'Recognise', preamble: '', front: '{{Height}}', back: '**Height:** {{Height}}' },
]

/** What the fake vault answers with. A test changes them as it goes. */
interface VaultAnswers {
  error?: ErrorCode
  problems?: readonly DeckProblem[]
  isUnreachable?: boolean
  wrote?: CardsFailure
}

const createVault = (answers: VaultAnswers) => {
  const written: Parameters<Cards['writeCardModel']>[] = []
  /** Each field rename the tab requested from the vault. */
  const renamed: string[] = []
  let version = 1
  let fields: readonly string[] = ['Height', 'Life span']
  let templates: readonly VaultTemplate[] = TEMPLATES

  const core: Cards = {
    cardModels: async () => ({ cardModels: [], total: 0 }),
    createDeck: async (title) => asValue({ path: `${title}.md` }),
    createCardModel: async (title) => asValue({ path: `${title}.md` }),
    renameField: async (path, { from, to }, observed) => {
      renamed.push(`${path} ${from} ${to} ${observed ?? '—'}`)
      return asValue({ decks: ['Animals.md'], cards: 3, notWritten: [], at: 'renamed' })
    },
    readDeck: async () => asFailure({ code: 'notFound' as const, bound: 0 }),
    writeDeck: async () => asValue({ at: '' }),
    readCardModel: async (path) => {
      if (answers.isUnreachable) throw new Error('out of reach')
      if (answers.error) return asFailure(answers.error)
      return asValue({
        cardModel: {
          path,
          title: 'Animal',
          fields,
          preamble: '',
          templates,
          tail: '',
          problems: answers.problems ?? [],
        },
        at: `version ${version}`,
      })
    },
    writeCardModel: async (...request) => {
      written.push(request)
      if (answers.wrote) return asFailure(answers.wrote)
      version += 1
      fields = request[1].fields
      templates = request[1].templates
      return asValue({ at: `version ${version}` })
    },
  }

  return {
    core,
    written,
    renamed,
    /** The file written from somewhere else, which the next read answers with. */
    setTemplates: (next: readonly VaultTemplate[]) => {
      version += 1
      templates = next
    },
  }
}

const openUnreadCardModel = async (answers: VaultAnswers = {}) => {
  const one = createVault(answers)
  const windowTabs = createMockTabWindow()
  const buffers = createBufferRecorder()
  /** Everything the window was given to say about this card model. */
  const messages: string[] = []
  const { kind } = createCardModelTabs(one.core, {
    component: CardModelTab,
    buffers: buffers.host,
    writeMessage: (text) => {
      messages.push(text)
    },
  })
  windowTabs.register(kind)
  const id = await windowTabs.openTab(CARD_MODEL, 'Animal.md')
  const tab = windowTabs.getTabState<CardModelTabState>(id) as CardModelTabState
  return { ...one, windowTabs, buffers, buffer: buffers.getLast(), kind, id, tab, messages }
}

const open = async (answers: VaultAnswers = {}) => {
  const one = await openUnreadCardModel(answers)
  await loadFile(one.buffer)
  one.buffer.setState({ status: 'clean' })
  return one
}

describe('a card model opened', () => {
  it('draws the fields in the order a person is requested for them', async () => {
    const { tab } = await open()

    expect(tab.data.cardModel.value.fields).toStrictEqual(['Height', 'Life span'])
  })

  it('gives every template an identity, which the file carries none of', async () => {
    const { tab } = await open()

    expect(tab.data.cardModel.value.templates[0]?.id).toBeTruthy()
    expect(tab.data.cardModel.value.templates[0]?.name).toBe('Recognise')
  })

  it('is called what the file is called, and by its title once the file is read', async () => {
    const { kind, tab, buffer } = await openUnreadCardModel()
    expect(kind.getTarget?.(tab)).toStrictEqual({ path: 'Animal.md', title: 'Animal.md' })

    await loadFile(buffer)

    expect(kind.getTarget?.(tab)).toStrictEqual({ path: 'Animal.md', title: 'Animal' })
  })

  it('takes no template before the file is read', async () => {
    const { tab, buffer } = await openUnreadCardModel()

    tab.templates.addTemplate('Name it')

    expect(tab.data.cardModel.value.templates).toStrictEqual([])
    expect(buffer.requests).toStrictEqual([])
  })
})

describe('a card model that could not be read', () => {
  it.each([
    ['notACardModel', 'notACardModel', t('cardModel.notACardModel')],
    ['notFound', 'unreadable', t('file.notRead')],
    ['unreadable', 'unreadable', t('file.notRead')],
  ] as const)('says why where the vault answers %s', async (code, error, message) => {
    const { tab, buffer } = await openUnreadCardModel({ error: code })

    expect(await loadFile(buffer)).toStrictEqual(asFailure(error))
    buffer.setState({ status: 'stuck', error })

    expect(tab.data.errorMessage.value).toBe(message)
    expect(tab.data.isRead.value).toBe(false)
  })

  it('says the vault could not be reached, where the read reached nothing', async () => {
    const { tab, buffer } = await openUnreadCardModel({ isUnreachable: true })

    await expect(loadFile(buffer)).rejects.toThrow('out of reach')
    buffer.setState({ status: 'stuck', error: 'unreachable' })

    expect(tab.data.errorMessage.value).toBe(t('file.unreachable'))
  })
})

describe('a card model written', () => {
  it('reaches the vault with its fields and templates, over the version the window gives', async () => {
    const { tab, buffer, written } = await open()
    tab.fields.addField('Weight')

    expect(await writeFile(buffer, 'version 1')).toStrictEqual(asValue('version 2'))

    expect(buffer.requests).toStrictEqual(['recordEdit'])
    expect(written).toStrictEqual([
      [
        'Animal.md',
        {
          fields: ['Height', 'Life span', 'Weight'],
          preamble: '',
          templates: TEMPLATES,
          tail: '',
        },
        'version 1',
      ],
    ])
  })

  it('makes the file where the window gives no version', async () => {
    const { buffer, written } = await open()

    await writeFile(buffer)

    expect(written[0]?.[2]).toBeNull()
  })

  it.each([
    ['unreadable', t('file.notSaved')],
    ['notACardModel', t('cardModel.notACardModel')],
  ] as const)('says why it failed where the vault answers %s', async (error, message) => {
    const { tab, buffer } = await open({ wrote: error })

    expect(await writeFile(buffer, 'version 1')).toStrictEqual(asFailure(error))
    buffer.setState({ status: 'stuck', error })

    expect(tab.data.errorMessage.value).toBe(message)
  })

  it('is the text sent where the file has the same fields and templates', async () => {
    const { tab, buffer } = await open()
    const sent = buffer.editor.getText()
    const found = sent.replaceAll(tab.data.cardModel.value.templates[0]?.id ?? '', 'another id')
    expect(buffer.editor.isSameText(found, sent)).toBe(true)

    tab.fields.addField('Weight')

    expect(buffer.editor.isSameText(buffer.editor.getText(), sent)).toBe(false)
  })
})

describe('a field renamed in a card model', () => {
  it('is renamed by the vault once the unsaved text is written', async () => {
    const { tab, buffer, renamed, messages } = await open()

    tab.fields.renameField('Height', 'Shoulder')
    await settle()

    expect(buffer.requests).toStrictEqual(['flush'])
    expect(renamed).toStrictEqual(['Animal.md Height Shoulder version 1'])
    expect(messages).toStrictEqual([t('cardModel.renamed', { cards: 3, decks: 1 })])
  })

  it('says that the vault gave no answer', async () => {
    const { tab, core, messages } = await open()
    core.renameField = async () => {
      throw new Error('out of reach')
    }

    tab.fields.renameField('Height', 'Shoulder')
    await settle()

    expect(messages).toHaveLength(1)
  })
})

describe('what is wrong with a card model', () => {
  it('remains against the template it was read against', async () => {
    const { tab } = await open({
      problems: [
        { kind: 'templateMissingASide', card: null, template: 0, field: '', text: 'no back' },
      ],
    })

    const template = tab.data.cardModel.value.templates[0]?.id ?? ''
    expect(tab.data.marks.value.at.get(template)).toStrictEqual(['no back'])
  })

  it('remains against the field it names at its current position against no template', async () => {
    const { tab } = await open({
      problems: [
        {
          kind: 'fieldDeclaredTwice',
          card: null,
          template: null,
          field: 'Height',
          text: 'declared twice',
        },
      ],
    })

    expect(tab.data.marks.value.fields.get('Height')).toStrictEqual(['declared twice'])
    expect(tab.data.marks.value.at.size).toBe(0)
  })

  it('is nothing at all where the vault reported none', async () => {
    const { tab } = await open()

    expect(tab.data.marks.value.at.size).toBe(0)
    expect(tab.data.marks.value.fields.size).toBe(0)
    expect(tab.data.marks.value.whole).toStrictEqual([])
  })
})

describe('a card model read again', () => {
  // The file has a problem that applies to one template, so a mark that
  // disappears is observable.
  const sideless: DeckProblem = {
    kind: 'templateMissingASide',
    card: null,
    template: 0,
    field: '',
    text: 'no back',
  }

  it('leaves what the editor draws standing, where the file reads the same', async () => {
    const { tab, buffer, setTemplates } = await open({ problems: [sideless] })
    const was = { cardModel: tab.data.cardModel.value, marks: tab.data.marks.value }

    await loadFile(buffer)
    setTemplates(TEMPLATES)
    await loadFile(buffer)

    // Each of them the same thing, and not merely a thing that reads the same:
    // a field under the keyboard is redrawn by anything else.
    expect(tab.data.cardModel.value).toBe(was.cardModel)
    expect(tab.data.marks.value).toBe(was.marks)
  })

  it('draws the file where it was written from somewhere else, and keeps the template that has its name', async () => {
    const { tab, buffer, setTemplates } = await open()
    const drawnId = tab.data.cardModel.value.templates[0]?.id
    const recall = { name: 'Recall', preamble: '', front: '{{Height}}', back: '{{Life span}}' }
    setTemplates([{ ...TEMPLATES[0]!, back: '{{Life span}}' }, recall])

    await loadFile(buffer)

    const [first, second] = tab.data.cardModel.value.templates
    expect(first).toMatchObject({ id: drawnId, name: 'Recognise', back: '{{Life span}}' })
    expect(second).toMatchObject(recall)
  })

  it('draws a template under another name anew', async () => {
    const { tab, buffer, setTemplates } = await open()
    const drawnId = tab.data.cardModel.value.templates[0]?.id
    setTemplates([{ ...TEMPLATES[0]!, name: 'Recall' }])

    await loadFile(buffer)

    expect(tab.data.cardModel.value.templates[0]?.name).toBe('Recall')
    expect(tab.data.cardModel.value.templates[0]?.id).not.toBe(drawnId)
  })
})

describe('a card model tab as the window lists it', () => {
  it('is the identity it opened under', async () => {
    const { kind } = await open()

    expect(kind.getIdentity?.('anything')).toBe('anything')
  })

  it('is the tab of its file at the name the file now carries', async () => {
    const { windowTabs, buffers, buffer, kind, tab, id } = await open()

    buffer.setState({ path: 'Beast.md' })

    expect(await windowTabs.openTab(CARD_MODEL, 'Beast.md')).toBe(id)
    expect(buffers.opened).toHaveLength(1)
    expect(kind.getTarget?.(tab)).toStrictEqual({ path: 'Beast.md', title: 'Animal' })
    expect(kind.getOpenTab?.(tab)).toStrictEqual({ path: 'Beast.md' })
  })

  it('makes a card model of the name and the folder, carrying the first field', async () => {
    const { core, kind } = await open()
    const createCardModel = vi.spyOn(core, 'createCardModel')

    await kind.createFile?.('plants', 'Plant')

    expect(createCardModel).toHaveBeenCalledExactlyOnceWith('Plant', 'plants', [
      t('cardModel.newField'),
    ])
  })
})

describe('a card model tab closed', () => {
  it('is read afresh where the file is opened again', async () => {
    const { windowTabs, buffers, buffer, tab, id } = await open()
    const was = tab.data.cardModel.value.templates[0]?.id

    expect(await windowTabs.requestClose(id)).toBe(true)
    const again = await windowTabs.openTab(CARD_MODEL, 'Animal.md')
    await loadFile(buffers.getLast())

    expect(buffer.requests).toStrictEqual(['close'])
    const { data } = windowTabs.getTabState<CardModelTabState>(again) as CardModelTabState
    expect(data.cardModel.value.templates[0]?.id).not.toBe(was)
  })

  it('stays where the window kept its file open', async () => {
    const { windowTabs, buffer, id } = await open()
    buffer.setCloseAnswer(false)

    expect(await windowTabs.requestClose(id)).toBe(false)
    expect(windowTabs.each(CARD_MODEL)).toHaveLength(1)
  })

  it('is a tab for each file open', async () => {
    const { windowTabs, buffers } = await open()

    await windowTabs.openTab(CARD_MODEL, 'Plant.md')
    await windowTabs.openTab(CARD_MODEL, 'Plant.md')

    expect(buffers.opened).toHaveLength(2)
    expect(windowTabs.each(CARD_MODEL)).toHaveLength(2)
  })
})
