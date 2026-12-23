import { effectScope, nextTick, ref, shallowRef } from 'vue'
import { describe, expect, it } from 'vitest'
import { useFieldScroll } from './useFieldScroll'

const HEIGHT = 300
const VISIBLE_HEIGHT = 100

const createField = async (isOpenAtFirst = true) => {
  const input = document.createElement('textarea')
  Object.defineProperties(input, {
    scrollHeight: { value: HEIGHT, writable: true },
    clientHeight: { value: VISIBLE_HEIGHT },
  })
  const field = shallowRef<HTMLTextAreaElement | null>(null)
  const text = ref('a long draft')
  const isWide = ref(false)
  const isOpen = ref(isOpenAtFirst)
  const recognition = shallowRef<{ draft: string }>()
  const isLong = effectScope().run(() =>
    useFieldScroll(field, {
      text,
      isWide,
      isOpen: () => isOpen.value,
      getRecognition: () => recognition.value,
    }),
  )!
  field.value = input
  await nextTick()
  const scrollAfter = async (change: () => void) => {
    input.scrollTop = 0
    change()
    await nextTick()
    return input.scrollTop
  }
  const hear = (draft: string) => {
    recognition.value = { draft }
    text.value = draft
  }
  return { input, field, text, isLong, isWide, isOpen, scrollAfter, hear }
}

describe('the scroll of a message field', () => {
  it('is at the end of the text once the field is drawn', async () => {
    const { input } = await createField()
    expect(input.scrollTop).toBe(HEIGHT)
  })

  it('goes to the end when the field opens, and stays when it closes', async () => {
    const { isOpen, scrollAfter } = await createField(false)
    expect(await scrollAfter(() => (isOpen.value = true))).toBe(HEIGHT)
    expect(await scrollAfter(() => (isOpen.value = false))).toBe(0)
  })

  it('goes to the end after each text of a dictation, and again when that text changes the width', async () => {
    const { isWide, scrollAfter, hear } = await createField()
    expect(await scrollAfter(() => hear('buy'))).toBe(HEIGHT)
    expect(await scrollAfter(() => hear('buy peas'))).toBe(HEIGHT)
    expect(await scrollAfter(() => (isWide.value = true))).toBe(HEIGHT)
  })

  it('stays when the text is typed, also when the typing changes the width', async () => {
    const { text, isWide, scrollAfter, hear } = await createField()
    hear('buy peas')
    await nextTick()
    expect(await scrollAfter(() => (text.value = 'buy ripe peas'))).toBe(0)
    expect(await scrollAfter(() => (isWide.value = true))).toBe(0)
    expect(await scrollAfter(() => (text.value = 'buy peas'))).toBe(0)
  })

  it('stays when the width changes and nothing was dictated', async () => {
    const { isWide, scrollAfter } = await createField()
    expect(await scrollAfter(() => (isWide.value = true))).toBe(0)
  })

  it('keeps the scroll after the field is removed', async () => {
    const { field, scrollAfter } = await createField()
    expect(await scrollAfter(() => (field.value = null))).toBe(0)
  })

  it('returns true for a text longer than the field and false for a shorter one', async () => {
    const { input, text, isLong } = await createField()
    text.value = 'a longer draft'
    await nextTick()
    expect(isLong.value).toBe(true)
    Object.assign(input, { scrollHeight: VISIBLE_HEIGHT })
    text.value = 'peas'
    await nextTick()
    expect(isLong.value).toBe(false)
  })
})
