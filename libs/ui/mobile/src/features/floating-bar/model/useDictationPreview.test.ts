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
  const dictation = effectScope().run(() =>
    useDictationPreview(draft, () => recognition.value, input),
  )!
  const hear = async (words: string, start: number) => {
    recognition.value = { draft: words, start }
    draft.value = words
    await nextTick()
  }
  return { draft, recognition, dictation, hear }
}

describe('the words a dictation fades in', () => {
  it('fades the word revised in the middle and every word after it', async () => {
    const { dictation, hear } = createPreview('')
    await hear('buy ripe peas', 0)
    await hear('buy red peas', 0)
    expect(dictation.preview.value).toMatchObject({
      before: 'buy ',
      parts: ['red', ' ', 'peas'],
      lastWord: 2,
    })
  })

  it('fades from where the dictation started when the first word heard runs on from the text', async () => {
    const { dictation, hear } = createPreview('Plan:')
    await hear('Plan:buy', 5)
    await hear('Plan:bud', 5)
    expect(dictation.preview.value).toMatchObject({ before: 'Plan:', parts: ['bud'], lastWord: 0 })
  })

  it('fades the first word of the text when it is revised', async () => {
    const { dictation, hear } = createPreview('')
    await hear('Buy peas', 0)
    await hear('Bye peas', 0)
    expect(dictation.preview.value).toMatchObject({ before: '', parts: ['Bye', ' ', 'peas'] })
  })

  it('keeps a run of blanks as one part', async () => {
    const { dictation, hear } = createPreview('')
    await hear('buy  peas', 0)
    expect(dictation.preview.value?.parts).toEqual(['buy', '  ', 'peas'])
  })

  it('ends the fade on the last word, not on the blank after it', async () => {
    const { dictation, hear } = createPreview('')
    await hear('buy peas ', 0)
    expect(dictation.preview.value).toMatchObject({ parts: ['buy', ' ', 'peas', ' '], lastWord: 2 })
  })

  it('fades nothing when only a blank was heard', async () => {
    const { dictation, hear } = createPreview('Buy')
    await hear('Buy ', 3)
    expect(dictation.preview.value).toBeNull()
  })

  it('stops the fade when the next thing heard is a blank', async () => {
    const { dictation, hear } = createPreview('')
    await hear('Buy peas', 0)
    await hear('Buy peas ', 0)
    expect(dictation.preview.value).toBeNull()
  })

  it('fades nothing when the dictation starts at the end of a text that has just arrived', async () => {
    const { dictation, hear } = createPreview('')
    await hear('Buy peas', 8)
    expect(dictation.preview.value).toBeNull()
  })

  it('fades nothing when the words heard are taken back to where the dictation started', async () => {
    const { dictation, hear } = createPreview('Buy')
    await hear('Buy peas', 3)
    await hear('Buy', 3)
    expect(dictation.preview.value).toBeNull()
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
