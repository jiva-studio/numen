/**
 * Document text replacement that keeps the selection at the text it is in.
 */
import {
  type ChangeSet,
  EditorSelection,
  Transaction,
  type EditorState,
  type SelectionRange,
  type TransactionSpec,
} from '@codemirror/state'
import { findTextChanges } from './textChanges'

const isLineAddedAt = (state: EditorState, changes: ChangeSet, pos: number): boolean => {
  if (pos === state.doc.length || state.doc.lineAt(pos).from !== pos) return false
  const start = changes.mapPos(pos, -1)
  const end = changes.mapPos(pos, 1)
  return start < end && changes.apply(state.doc).sliceString(end - 1, end) === '\n'
}

const mapRange = (
  state: EditorState,
  changes: ChangeSet,
  range: SelectionRange,
): SelectionRange => {
  if (range.empty) {
    const side = isLineAddedAt(state, changes, range.head) ? 1 : -1
    return EditorSelection.cursor(changes.mapPos(range.head, side))
  }
  const from = changes.mapPos(range.from, 1)
  const to = Math.max(from, changes.mapPos(range.to, -1))
  return range.anchor <= range.head
    ? EditorSelection.range(from, to)
    : EditorSelection.range(to, from)
}

/** The changes that make the document `newText`, one for each place that differs. */
export const createTextChange = (state: EditorState, newText: string): ChangeSet => {
  const next = state.toText(newText).toString()
  return state.changes(
    findTextChanges(state.doc.toString(), next).map(({ start, end, text }) => ({
      from: start,
      to: end,
      insert: state.toText(text),
    })),
  )
}

/** The transaction of changes made outside the editor: the selection keeps its text, and undo skips them. */
export const createOutsideTransaction = (
  state: EditorState,
  changes: ChangeSet,
): TransactionSpec => ({
  changes,
  selection: EditorSelection.create(
    state.selection.ranges.map((range) => mapRange(state, changes, range)),
    state.selection.mainIndex,
  ),
  annotations: Transaction.addToHistory.of(false),
})

/** Makes `newText` the document and keeps the selection at the text it is in. */
export const replace = (state: EditorState, newText: string): TransactionSpec =>
  createOutsideTransaction(state, createTextChange(state, newText))
