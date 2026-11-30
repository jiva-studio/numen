import { describe, expect, it, vi } from 'vitest'
import zlib from 'node:zlib'
import type { Locator } from 'playwright/test'
import {
  pickOtherWords,
  planAnswers,
  planSheetTexts,
  readKitSheets,
  readPdfPages,
  readPosition,
  readSheetNumbers,
} from './identity-kit.js'
import { submitRestore } from './identity.js'
import { getChoosePattern, getPlanItemPattern, getPlanLinePattern } from './subscription.js'

const WORDS = ['zoo', 'zoo', 'cat', 'dog', 'zoo', 'fox', 'owl', 'hen', 'ant', 'bee', 'elk', 'yak']

describe('submitRestore', () => {
  const createRestore = () => {
    const restore = { click: vi.fn(), isEnabled: vi.fn().mockResolvedValue(true) }
    const problem = { isVisible: vi.fn().mockResolvedValue(false) }
    const fingerprint = { isVisible: vi.fn().mockResolvedValue(false) }
    const choose = vi.fn()
    const proceed = vi.fn()
    const getRestoreControl = (role: string, options?: { name: string }) =>
      role === 'alert' ? problem : options?.name === 'Restoring…' ? { isVisible: async () => false } : restore
    const dialog = { getByRole: getRestoreControl }
    const keyStorage = {
      isVisible: vi.fn().mockResolvedValue(false),
      getByRole: (role: string) => {
        if (role === 'radio') return { check: choose }
        if (role === 'button') return { click: proceed }
        return { isVisible: async () => false }
      },
    }
    const submit = () =>
      submitRestore(
        dialog as unknown as Locator,
        keyStorage as unknown as Locator,
        fingerprint as unknown as Locator,
      )
    return { restore, problem, fingerprint, keyStorage, choose, proceed, submit }
  }

  it('answers a delayed key storage question and waits for the fingerprint', async () => {
    const recovery = createRestore()
    const { keyStorage, fingerprint, choose, proceed, submit } = recovery
    keyStorage.isVisible
      .mockResolvedValueOnce(false)
      .mockResolvedValueOnce(false)
      .mockImplementation(async () => proceed.mock.calls.length === 0)
    fingerprint.isVisible.mockImplementation(async () => proceed.mock.calls.length > 0)

    await submit()

    expect(choose).toHaveBeenCalledOnce()
    expect(proceed).toHaveBeenCalledOnce()
    expect(fingerprint.isVisible).toHaveLastResolvedWith(true)
  })

  it('waits for the restore error without answering a key storage question', async () => {
    const { problem, choose, submit } = createRestore()
    problem.isVisible.mockResolvedValueOnce(false).mockResolvedValue(true)

    await submit()

    expect(problem.isVisible).toHaveLastResolvedWith(true)
    expect(choose).not.toHaveBeenCalled()
  })

  it('leaves invalid input on the form when restore is disabled', async () => {
    const { restore, keyStorage, submit } = createRestore()
    restore.isEnabled.mockResolvedValue(false)

    await submit()

    expect(restore.click).not.toHaveBeenCalled()
    expect(keyStorage.isVisible).not.toHaveBeenCalled()
  })
})

describe('readPosition', () => {
  it('reads the place a confirmation asks for', () => {
    expect(readPosition('Word 4')).toBe(4)
    expect(readPosition('Word 12')).toBe(12)
  })

  it('refuses a label that is not a confirmation', () => {
    expect(() => readPosition('Recovery words')).toThrow('not the label of a confirmation')
  })
})

describe('planAnswers', () => {
  it('returns the word at each requested position', () => {
    expect(planAnswers([3, 4, 12], WORDS)).toStrictEqual(['cat', 'dog', 'yak'])
  })

  it('puts the mistake in the place of a word that is not the mistake', () => {
    expect(planAnswers([1, 3, 4], WORDS, 'zoo')).toStrictEqual(['zoo', 'zoo', 'dog'])
    expect(planAnswers([1, 2, 3], WORDS, 'zoo')).toStrictEqual(['zoo', 'zoo', 'zoo'])
  })

  it('refuses a place the words do not have', () => {
    expect(() => planAnswers([13], WORDS)).toThrow('word 13 of 12')
  })

  it('rejects a wrong word at every requested position', () => {
    expect(() => planAnswers([1, 2, 5], WORDS, 'zoo')).toThrow('nothing can take its place')
  })
})

describe('the names of the buttons of the card', () => {
  it('names the row that chooses a plan with the name, the size and the price of the plan', () => {
    expect(getChoosePattern('Plus').test('Choose Plus, 100 GB, $10 / month')).toBe(true)
    expect(getChoosePattern('Plus', 100).test('Choose Plus, 100 GB, $10 / month')).toBe(true)
    expect(getChoosePattern('Plus', 10).test('Choose Plus, 100 GB, $10 / month')).toBe(false)
    expect(getChoosePattern('Plus').test('Choose Plus Pro, 100 GB')).toBe(false)
  })
})

describe('getPlanLinePattern', () => {
  it('matches the plan row with the name in front', () => {
    expect(getPlanLinePattern('Plus', 100).test('Plus, 100 GB, $10 / month')).toBe(true)
    expect(getPlanLinePattern('Plus', 100).test('Plus, 100 GB')).toBe(true)
  })

  it('does not match another size or the detail of a plan to choose', () => {
    expect(getPlanLinePattern('Plus', 100).test('10 GB, $5 / month')).toBe(false)
    expect(getPlanLinePattern('Plus', 100).test('100 GB, $10 / month')).toBe(false)
    expect(getPlanLinePattern('Plus', 100).test('100 GB of synced files')).toBe(false)
  })
})

const SHEETS = [
  Array.from({ length: 33 }, (_, index) => `a${index + 1}`),
  Array.from({ length: 33 }, (_, index) => `b${index + 1}`),
  Array.from({ length: 33 }, (_, index) => `c${index + 1}`),
]

describe('readSheetNumbers', () => {
  it('reads one sheet and two sheets in the order given', () => {
    expect(readSheetNumbers('2')).toStrictEqual([2])
    expect(readSheetNumbers('1 and 3')).toStrictEqual([1, 3])
    expect(readSheetNumbers('3 and 1')).toStrictEqual([3, 1])
  })

  it('refuses a text that does not name sheets of a kit of three', () => {
    expect(() => readSheetNumbers('four')).toThrow('does not name sheets')
    expect(() => readSheetNumbers('0')).toThrow('does not name sheets')
    expect(() => readSheetNumbers('1 and 4')).toThrow('does not name sheets')
    expect(() => readSheetNumbers('')).toThrow('does not name sheets')
  })
})

describe('planSheetTexts', () => {
  it('writes the words of each named sheet with one space between them', () => {
    expect(planSheetTexts(SHEETS, [3, 1])).toStrictEqual([
      SHEETS[2]?.join(' '),
      SHEETS[0]?.join(' '),
    ])
  })

  it('replaces exactly one word of the sheet with the mistake and no other sheet', () => {
    const [first, second] = planSheetTexts(SHEETS, [1, 2], 2)
    expect(first).toBe(SHEETS[0]?.join(' '))
    const changed = (second ?? '').split(' ')
    expect(changed).toHaveLength(33)
    const differences = changed.filter((word, at) => word !== SHEETS[1]?.[at])
    expect(differences).toHaveLength(1)
  })

  it('replaces the word with another word of the list that is not the word itself', () => {
    const sheets = [Array.from({ length: 33 }, () => 'academic'), ...SHEETS.slice(1)]
    const [text] = planSheetTexts(sheets, [1], 1)
    expect(text).not.toBe(sheets[0]?.join(' '))
    expect((text ?? '').split(' ')).toHaveLength(33)
  })

  it('refuses a mistake in a sheet that is not typed and a sheet the kit does not have', () => {
    expect(() => planSheetTexts(SHEETS, [1, 2], 3)).toThrow('not among the sheets')
    expect(() => planSheetTexts(SHEETS.slice(0, 1), [2])).toThrow('no sheet 2')
  })
})

describe('pickOtherWords', () => {
  it('gives twelve words that are not the words given', () => {
    const own = 'legal winner thank year wave sausage worth useful legal winner thank yellow'.split(
      ' ',
    )
    const other = pickOtherWords(own)
    expect(other).toHaveLength(12)
    expect(other.join(' ')).not.toBe(own.join(' '))
    expect(pickOtherWords(other).join(' ')).not.toBe(other.join(' '))
  })
})

const writeStream = (content: Buffer): Buffer =>
  Buffer.concat([
    Buffer.from(`<</Length ${content.length}>>\nstream\n`, 'latin1'),
    content,
    Buffer.from('\nendstream\n', 'latin1'),
  ])

describe('readPdfPages', () => {
  it('reads the shown strings of each page, inflated or plain, in the order they are drawn', () => {
    const first = Buffer.from('BT 1 0 0 1 10 10 Tm (Sheet 1 of 3) Tj ET BT (acid) Tj ET', 'latin1')
    const second = Buffer.from('BT (Kit \\(A1\\)) Tj ET BT (acne) Tj ET', 'latin1')
    const pdf = Buffer.concat([
      Buffer.from('%PDF-1.3\n', 'latin1'),
      writeStream(zlib.deflateSync(first)),
      writeStream(second),
      writeStream(Buffer.from('no text here', 'latin1')),
    ])
    expect(readPdfPages(pdf)).toStrictEqual([
      ['Sheet 1 of 3', 'acid'],
      ['Kit \\(A1\\)', 'acne'],
    ])
  })

  it('keeps a stream byte that matches the first byte of a line ending', () => {
    const content = Buffer.from('BT (acid) Tj ET\n%\xae', 'latin1')
    const compressed = zlib.deflateSync(content)
    expect(compressed.at(-1)).toBe(0x0d)
    expect(readPdfPages(writeStream(compressed))).toStrictEqual([['acid']])
  })
})

describe('readKitSheets', () => {
  it('keeps the strings of a page that are one lower-case word', () => {
    expect(
      readKitSheets([
        ['Numen recovery kit', '1', 'academic', '2', 'acid', 'C0DE', 'Kept at:'],
        ['acne', 'ACID', 'a b'],
      ]),
    ).toStrictEqual([['academic', 'acid'], ['acne']])
  })
})

describe('getPlanItemPattern', () => {
  it('matches the item of the plan with or without its size and price', () => {
    expect(getPlanItemPattern('Pro').test('Pro')).toBe(true)
    expect(getPlanItemPattern('Pro').test('Pro 250 GB, $15 / month')).toBe(true)
    expect(getPlanItemPattern('Pro').test('Pro250 GB, $15 / month')).toBe(true)
  })

  it('does not match a plan whose name only starts with the name', () => {
    expect(getPlanItemPattern('Pro').test('Professional 1 TB')).toBe(false)
    expect(getPlanItemPattern('Plus').test('Pro 250 GB')).toBe(false)
  })
})
