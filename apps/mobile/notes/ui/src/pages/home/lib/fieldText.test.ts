import { describe, expect, it } from 'vitest'
import { setFieldText } from './fieldText'

function createField(text: string, start: number, end = start): HTMLTextAreaElement {
  const field = document.createElement('textarea')
  field.value = text
  field.setSelectionRange(start, end)
  return field
}

const getTextFrom = (field: HTMLTextAreaElement): string => field.value.slice(field.selectionStart)

const getSelectedText = (field: HTMLTextAreaElement): string =>
  field.value.slice(field.selectionStart, field.selectionEnd)

describe('setFieldText', () => {
  it('leaves the caret at the start of its line when a line is added right above it', () => {
    const field = createField('milk\nbread\n', 5)

    setFieldText(field, 'milk\neggs\nbread\n')

    expect(getTextFrom(field)).toBe('bread\n')
    expect(getSelectedText(field)).toBe('')
  })

  it('leaves the same line selected when a line is added right above it', () => {
    const field = createField('milk\nbread\n', 5, 10)

    setFieldText(field, 'milk\neggs\nbread\n')

    expect(getSelectedText(field)).toBe('bread')
  })

  it('leaves the caret in an empty line when a line is added right below it', () => {
    const field = createField('milk\n\nbread\n', 5)

    setFieldText(field, 'milk\n\neggs\nbread\n')

    expect(getTextFrom(field)).toBe('\neggs\nbread\n')
  })
})
