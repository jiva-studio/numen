import { EditorView, ViewPlugin } from '@codemirror/view'
import { isWritable } from './writable'

function isInTable(node: Node | null | undefined): boolean {
  return (node instanceof Element ? node : node?.parentElement)?.closest('.cm-table') != null
}

/** The browser copies the selected cells of a read-only table as displayed. */
export const copySelection = ViewPlugin.define((view: EditorView) => {
  const onCopy = (event: ClipboardEvent) => {
    if (isWritable(view.state)) return
    const root = view.root as Partial<Pick<Document, 'getSelection'>>
    const selection = root.getSelection
      ? root.getSelection()
      : view.dom.ownerDocument.getSelection()
    if (isInTable(selection?.anchorNode) || isInTable(selection?.focusNode)) event.stopPropagation()
  }
  view.contentDOM.addEventListener('copy', onCopy, true)
  return {
    destroy: () => view.contentDOM.removeEventListener('copy', onCopy, true),
  }
})
