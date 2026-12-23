import { findTextChanges } from '@/entities/note'

/** What a text field of the page has that changing its text needs. */
interface TextField {
  readonly value: string
  readonly selectionStart: number
  readonly selectionEnd: number
  readonly selectionDirection: 'forward' | 'backward' | 'none'
  setRangeText(text: string, start: number, end: number, mode: 'preserve'): void
  setSelectionRange(start: number, end: number, direction: TextField['selectionDirection']): void
}

/**
 * Makes `text` the text of the field and replaces only the characters that differ, so the caret, the selection and
 * the scroll stay. Lines added right above the line of the caret leave the caret on its line.
 */
export function setFieldText(field: TextField, text: string): void {
  for (const change of findTextChanges(field.value, text).reverse()) {
    const { selectionStart, selectionEnd, selectionDirection } = field
    const isAtLineStart = change.start === 0 || field.value[change.start - 1] === '\n'
    const isLineAdded = change.start === change.end && isAtLineStart && change.text.endsWith('\n')
    field.setRangeText(change.text, change.start, change.end, 'preserve')
    if (!isLineAdded || selectionStart !== change.start) continue
    const { length } = change.text
    field.setSelectionRange(selectionStart + length, selectionEnd + length, selectionDirection)
  }
}
