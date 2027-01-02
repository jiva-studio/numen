import { effectScope, nextTick, ref } from 'vue'
import { describe, expect, it } from 'vitest'
import { useWideField } from './useWideField'

const LINE = 20

const createWideField = () => {
  const text = ref('')
  const isRowTaken = ref(false)
  const isWide = effectScope().run(() =>
    useWideField(
      text,
      ref(true),
      () => text.value.length > LINE,
      () => isRowTaken.value,
    ),
  )!
  const write = async (length: number, padding = '') => {
    text.value = 'a'.repeat(length) + padding
    await nextTick()
    await nextTick()
  }
  const takeRow = async (isTaken: boolean) => {
    isRowTaken.value = isTaken
    await nextTick()
    await nextTick()
  }
  return { isWide, write, takeRow }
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

  it('counts only the text inside the surrounding blanks when going narrow again', async () => {
    const { isWide, write } = createWideField()
    await write(LINE + 2)
    await write(10, '  ')
    expect(isWide.value).toBe(false)
  })

  it('goes back between the buttons when the text is cleared', async () => {
    const { isWide, write } = createWideField()
    await write(LINE + 2)
    await write(0)
    expect(isWide.value).toBe(false)
  })

  it('takes the whole width with the first word of a dictation, and not before it', async () => {
    const { isWide, write, takeRow } = createWideField()
    await takeRow(true)
    await write(0, '  ')
    expect(isWide.value).toBe(false)
    await write(1)
    expect(isWide.value).toBe(true)
  })

  it('keeps the whole width while the dictation runs, however much of the text it takes back', async () => {
    const { isWide, write, takeRow } = createWideField()
    await takeRow(true)
    await write(LINE)
    await write(4)
    expect(isWide.value).toBe(true)
  })
})
