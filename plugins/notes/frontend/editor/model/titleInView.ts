/**
 * Tells whether the title of the text, a heading of the first level it starts with, is in view below what the embedder
 * draws over the editor. The heading leaves the document once it is scrolled far away, so its place is computed.
 */
import { syntaxTree } from '@codemirror/language'
import { ViewPlugin, type EditorView } from '@codemirror/view'
import { titleHandler } from '../lib/outside'
import { getScrollRoom } from './scrollRoom'

const TITLES = new Set(['ATXHeading1', 'SetextHeading1'])

/** Null while the text is not parsed yet. */
function readTitleInView(view: EditorView): boolean | null {
  const tree = syntaxTree(view.state)
  if (tree.length === 0 && view.state.doc.length > 0) return null
  const first = tree.topNode.firstChild
  if (!first || !TITLES.has(first.name)) return false
  const { bottom } = view.lineBlockAt(first.from)
  return view.documentPadding.top + bottom - view.scrollDOM.scrollTop > getScrollRoom(view).top
}

export const titleInView = ViewPlugin.define((view) => {
  let isInView: boolean | null = null

  const request = {
    key: 'title-in-view',
    read: readTitleInView,
    write: (next: boolean | null): void => {
      if (next === null || next === isInView) return
      isInView = next
      view.state.facet(titleHandler)(next)
    },
  }
  const measure = (): void => view.requestMeasure(request)

  measure()
  view.scrollDOM.addEventListener('scroll', measure, { passive: true })
  return {
    update: (update) => {
      const isParsed = syntaxTree(update.startState) !== syntaxTree(update.state)
      if (update.docChanged || update.geometryChanged || isParsed) measure()
    },
    destroy: () => view.scrollDOM.removeEventListener('scroll', measure),
  }
})
