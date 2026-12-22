import { effectScope, nextTick, ref } from 'vue'
import { describe, expect, it } from 'vitest'
import { useWideField } from './useWideField'

const LINE = 20

const createWideField = () => {
  const text = ref('')
  const isWide = effectScope().run(() =>
    useWideField(text, ref(true), () => text.value.length > LINE),
  )!
  const write = async (length: number) => {
    text.value = 'a'.repeat(length)
    await nextTick()
    await nextTick()
  }
  return { isWide, write }
}

describe('the width of a message field', () => {
  it('stays between the buttons while the text fits on one line', async () => {
    const { isWide, write } = createWideField()
    await write(LINE)
    expect(isWide.value).toBe(false)
  })

  it('takes the whole width once the text needs a second line, and keeps it for a little shorter text', async () => {
    const { isWide, write } = createWideField()
    await write(LINE + 2)
    expect(isWide.value).toBe(true)
    await write(11)
    expect(isWide.value).toBe(true)
  })

  it('goes back between the buttons when the text is less than half as long', async () => {
    const { isWide, write } = createWideField()
    await write(LINE + 2)
    await write(10)
    expect(isWide.value).toBe(false)
  })

  it('goes back between the buttons when the text is cleared', async () => {
    const { isWide, write } = createWideField()
    await write(LINE + 2)
    await write(0)
    expect(isWide.value).toBe(false)
  })
})
