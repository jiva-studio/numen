import type { EditorState } from '@codemirror/state'

/** Whether the marks between `from` and `to` are shown as written: never in a text that is only read. */
export const isSelected = (state: EditorState, from: number, to: number): boolean =>
  !state.readOnly && state.selection.ranges.some((range) => range.from <= to && range.to >= from)
