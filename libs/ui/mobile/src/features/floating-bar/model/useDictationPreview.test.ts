import { effectScope, nextTick, ref } from 'vue'
import { describe, expect, it } from 'vitest'
import { useDictationPreview } from './useDictationPreview'

interface Recognition {
  draft: string
  start: number
}

const createPreview = (text: string, field: HTMLTextAreaElement | null = null) => {
  const draft = ref(text)
  const recognition = ref<Recognition | undefined>()
  const input = ref(field)
  let time = 1000
  const dictation = effectScope().run(() =>
    useDictationPreview(
      draft,
      () => recognition.value,
      input,
      () => time,
    ),
  )!
  const advance = (duration: number) => {
    time += duration
  }
  const hear = async (words: string, start: number) => {
    recognition.value = { draft: words, start }
    draft.value = words
    await nextTick()
  }
  return { draft, recognition, dictation, hear, advance }
}

const getAnimatedWords = (
  preview: ReturnType<typeof createPreview>['dictation']['preview']['value'],
) =>
  (preview?.parts ?? [])
    .filter(({ key }) => key.startsWith('word-'))
    .map(({ isRevised, letters }) => ({
      isRevised,
      typed: letters
        .filter(({ delay }) => delay !== undefined)
        .map(({ text }) => text)
        .join(''),
    }))

const getText = (preview: ReturnType<typeof createPreview>['dictation']['preview']['value']) =>
  (preview?.parts ?? []).flatMap(({ letters }) => letters.map(({ text }) => text)).join('')

describe('the words a dictation adds', () => {
  it('keeps the text on either side of an inserted word in separate still stretches', async () => {
    const { dictation, hear } = createPreview('buy peas')
    await hear('buy red peas', 0)
    const { parts, lastId } = dictation.preview.value!
    const word = parts[1]!
    expect(parts.map(({ key }) => key)).toEqual([`before-${word.id}`, `word-${word.id}`, 'end'])
    expect(parts.map(({ isRevised }) => isRevised)).toEqual([false, true, false])
    expect(parts.map(({ letters }) => letters.map(({ text }) => text).join(''))).toEqual([
      'buy',
      ' red',
      ' peas',
    ])
    expect(lastId).toBe(word.id)
  })

  it('starts a fresh revision exactly when the previous one ends', async () => {
    const { dictation, hear, advance } = createPreview('buy peas')
    await hear('buy red peas', 0)
    const first = dictation.preview.value!.lastId
    advance(200)
    await hear('buy ripe peas', 0)
    expect(dictation.preview.value!.lastId).toBeGreaterThan(first)
  })

  it('keeps the letter that starts at the arrival time in its original place', async () => {
    const { dictation, hear, advance } = createPreview('')
    await hear('buy', 0)
    const first = dictation.preview.value!.parts[0]!.letters
    advance(60)
    await hear('buy peas', 0)
    const [word, next] = dictation.preview.value!.parts
    expect(word!.letters).toEqual(first)
    expect(next!.letters[0]!.delay).toBe(120)
  })

  it('settles a word at the exact end of its last letter', async () => {
    const { dictation, hear, advance } = createPreview('')
    await hear('buy', 0)
    advance(370)
    await hear('buy peas', 0)
    expect(getAnimatedWords(dictation.preview.value)).toEqual([
      { isRevised: false, typed: ' peas' },
    ])
  })

  it('are typed letter by letter after the text before them', async () => {
    const { dictation, hear } = createPreview('Plan:')
    await hear('Plan: buy peas', 5)
    expect(getText(dictation.preview.value)).toBe('Plan: buy peas')
    expect(getAnimatedWords(dictation.preview.value)).toEqual([
      { isRevised: false, typed: ' buy' },
      { isRevised: false, typed: ' peas' },
    ])
  })

  it('go on as they are, with the next words behind them, when a new frame arrives', async () => {
    const { dictation, hear, advance } = createPreview('')
    await hear('buy ripe', 0)
    const listLetters = () => dictation.preview.value!.parts.flatMap(({ letters }) => letters)
    const letters = listLetters()
    advance(200)
    await hear('buy ripe peas', 0)
    expect(listLetters().slice(0, letters.length)).toEqual(letters)
    const starts = listLetters().map(
      ({ delay }, index) => delay! + (index < letters.length ? 0 : 200),
    )
    expect(starts).toEqual(starts.map((_, index) => index * 60))
  })

  it('are there as a whole once their letters have appeared', async () => {
    const { dictation, hear, advance } = createPreview('')
    await hear('buy ripe', 0)
    advance(2000)
    await hear('buy ripe peas', 0)
    expect(getAnimatedWords(dictation.preview.value)).toEqual([
      { isRevised: false, typed: ' peas' },
    ])
  })

  it('are not drawn once they are taken back', async () => {
    const { dictation, hear } = createPreview('Buy')
    await hear('Buy peas', 3)
    await hear('Buy', 3)
    expect(dictation.preview.value).toBeNull()
  })
})

describe('the words a dictation corrects', () => {
  it('are revised in their place, and every other word stays as it is', async () => {
    const { dictation, hear, advance } = createPreview('')
    await hear('buy ripe peas and beans', 0)
    advance(5000)
    await hear('buy red peas and beans', 0)
    expect(getText(dictation.preview.value)).toBe('buy red peas and beans')
    expect(getAnimatedWords(dictation.preview.value)).toEqual([{ isRevised: true, typed: '' }])
  })

  it('show another case or mark at once', async () => {
    const { dictation, hear, advance } = createPreview('')
    await hear('buy peas and beans', 0)
    advance(5000)
    await hear('Buy peas, and beans.', 0)
    expect(dictation.preview.value).toBeNull()
  })

  it('are typed on from the letters they share while they are typed', async () => {
    const { dictation, hear, advance } = createPreview('')
    await hear('Поми', 0)
    const [first] = dictation.preview.value!.parts
    advance(100)
    await hear('Помимо', 0)
    const [word] = dictation.preview.value!.parts
    expect(word!.key).toBe(first!.key)
    expect(word!.letters.slice(0, 4)).toEqual(first!.letters)
    expect(word!.letters.slice(4).map(({ text, delay }) => [text, delay])).toEqual([
      ['м', 140],
      ['о', 200],
    ])
  })

  it('keep their letters and type the added ones when the last word has grown', async () => {
    const { dictation, hear, advance } = createPreview('')
    await hear('и Поми.', 0)
    advance(5000)
    await hear('и Помимо', 0)
    expect(getAnimatedWords(dictation.preview.value)).toEqual([{ isRevised: false, typed: 'мо' }])
  })

  it('are revised when the last word is another one', async () => {
    const { dictation, hear, advance } = createPreview('')
    await hear('в среднем.', 0)
    advance(5000)
    await hear('в среду.', 0)
    expect(getAnimatedWords(dictation.preview.value)).toEqual([{ isRevised: true, typed: '' }])
  })

  it('go on with a revision that runs when the word changes once more', async () => {
    const { dictation, hear, advance } = createPreview('')
    await hear('buy ripe peas', 0)
    advance(5000)
    await hear('buy red peas', 0)
    const getKeys = () => dictation.preview.value!.parts.map(({ key }) => key)
    const keys = getKeys()
    advance(100)
    await hear('buy raw peas', 0)
    expect(getKeys()).toEqual(keys)
    advance(500)
    await hear('buy big peas', 0)
    expect(getKeys()).not.toEqual(keys)
  })
})

describe('when the fade stops', () => {
  it('stops when the text is typed over and no longer matches what was heard', async () => {
    const { draft, dictation, hear } = createPreview('')
    await hear('buy peas', 0)
    draft.value = 'buy peas and beans'
    await nextTick()
    expect(dictation.preview.value).toBeNull()
  })

  it('stops when the text changes after the dictation has ended', async () => {
    const { draft, recognition, dictation, hear } = createPreview('')
    await hear('buy peas', 0)
    recognition.value = undefined
    draft.value = 'buy peas.'
    await nextTick()
    expect(dictation.preview.value).toBeNull()
  })

  it('keeps the fade when the dictation ends on the text it showed', async () => {
    const { recognition, dictation, hear } = createPreview('')
    await hear('buy peas', 0)
    const shown = dictation.preview.value
    recognition.value = undefined
    await nextTick()
    expect(dictation.preview.value).toBe(shown)
  })
})

describe('the scroll of the faded words', () => {
  it('follows the scroll of the field', () => {
    const field = document.createElement('textarea')
    Object.defineProperty(field, 'scrollTop', { value: 40 })
    const { dictation } = createPreview('', field)
    dictation.onScroll()
    expect(dictation.scrollTop.value).toBe(40)
  })

  it('is at the top without a field', () => {
    const { dictation } = createPreview('')
    dictation.scrollTop.value = 40
    dictation.onScroll()
    expect(dictation.scrollTop.value).toBe(0)
  })
})
