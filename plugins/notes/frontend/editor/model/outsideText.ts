/**
 * Text written into the document from outside while the keyboard composes a word.
 *
 * A change of the document ends the composition and loses its last characters, so the outside change waits until the
 * composition is over. The text given to the owner of the document contains it from the start.
 */
import { win } from '@numen/ui'
import type { ChangeSet } from '@codemirror/state'
import { EditorView, type ViewUpdate } from '@codemirror/view'
import { createOutsideTransaction, createTextChange, replace } from '../lib/change/replace'

/** The keyboard writes its last characters shortly after it reports the end of a composition. */
const CHECK_INTERVAL_MS = 50

const isComposing = (view: EditorView): boolean =>
  view.compositionStarted && view.state.facet(EditorView.editable)

export function createOutsideText(getView: () => EditorView | null) {
  let pending: ChangeSet | null = null
  let timer: number | undefined
  let wasComposing = false

  const cancel = (): void => {
    win.clearInterval(timer)
    timer = undefined
    pending = null
  }

  const apply = (): void => {
    const view = getView()
    if (!view || !pending) return
    const isStillComposing = isComposing(view)
    if (isStillComposing || wasComposing) {
      wasComposing = isStillComposing
      return
    }
    const changes = pending
    cancel()
    view.dispatch(createOutsideTransaction(view.state, changes))
  }

  return {
    /** Makes `text` the document, now or once the word the keyboard composes is complete. */
    put(view: EditorView, text: string): void {
      cancel()
      if (view.state.doc.toString() === text) return
      if (!isComposing(view)) {
        view.dispatch(replace(view.state, text))
        return
      }
      pending = createTextChange(view.state, text)
      wasComposing = true
      timer = win.setInterval(apply, CHECK_INTERVAL_MS)
    },
    /** The text of the document after `update`, with the outside change that waits. */
    readText(update: ViewUpdate): string {
      if (!pending) return update.state.doc.toString()
      pending = pending.map(update.changes)
      return pending.apply(update.state.doc).toString()
    },
    cancel,
  }
}
