/**
 * The part of the editor the embedder draws over, set as `--editor-room-above` and `--editor-room-below`: the caret is
 * scrolled clear of it, also when the keyboard leaves less of the editor in sight. Without them the editor scrolls as
 * CodeMirror does.
 */
import { win } from '@numen/ui'
import { EditorView, ViewPlugin } from '@codemirror/view'

export const getScrollRoom = (view: EditorView): { top: number; bottom: number } => {
  const { scrollPaddingTop, scrollPaddingBottom } = win.getComputedStyle(view.scrollDOM)
  return {
    top: Number.parseFloat(scrollPaddingTop) || 0,
    bottom: Number.parseFloat(scrollPaddingBottom) || 0,
  }
}

const getClearHeight = (view: EditorView): number => {
  const { top, bottom } = getScrollRoom(view)
  return view.scrollDOM.clientHeight - top - bottom
}

const caretScroller = ViewPlugin.define((view) => {
  let height = getClearHeight(view)

  const onResize = (): void => {
    const previous = height
    height = getClearHeight(view)
    if (height >= previous || !view.hasFocus || getScrollRoom(view).bottom === 0) return
    view.dispatch({ effects: EditorView.scrollIntoView(view.state.selection.main.head) })
  }

  const observer = typeof ResizeObserver === 'undefined' ? null : new ResizeObserver(onResize)
  observer?.observe(view.scrollDOM)
  // The room below is the padding of the content, which only its border box contains.
  observer?.observe(view.contentDOM, { box: 'border-box' })
  return { destroy: () => observer?.disconnect() }
})

export const scrollRoom = [EditorView.scrollMargins.of(getScrollRoom), caretScroller]
