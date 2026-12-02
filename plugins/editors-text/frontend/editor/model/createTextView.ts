import { defaultKeymap, history, historyKeymap } from '@codemirror/commands'
import { Compartment, EditorState, type Extension } from '@codemirror/state'
import {
  drawSelection,
  EditorView,
  highlightActiveLine,
  keymap,
  lineNumbers,
} from '@codemirror/view'
import type { EditorSettings } from '@numen/plugin-sdk'
import type { TextDocument } from './useTextFile'

/** A plain text editor over one element, and the document a text file reads and writes through it. */
export interface TextView {
  readonly view: EditorView
  readonly document: TextDocument
  applySettings(settings: EditorSettings): void
  destroy(): void
}

const DEFAULT_SETTINGS: EditorSettings = { lineNumbers: false, softWrap: true }

const theme = EditorView.theme({
  '&': { blockSize: '100%', fontSize: 'var(--numen-text-2)' },
  '.cm-scroller': { fontFamily: 'var(--numen-font-mono)' },
})

const getLineNumbers = (settings: EditorSettings): Extension =>
  settings.lineNumbers ? lineNumbers() : []

const getWrap = (settings: EditorSettings): Extension =>
  settings.softWrap ? EditorView.lineWrapping : []

export function createTextView(
  parent: HTMLElement,
  text: string,
  settings: EditorSettings | undefined,
  onEdit: () => void,
): TextView {
  const numbers = new Compartment()
  const wrap = new Compartment()
  const initial = settings ?? DEFAULT_SETTINGS
  const view = new EditorView({
    parent,
    state: EditorState.create({
      doc: text,
      extensions: [
        history(),
        drawSelection(),
        highlightActiveLine(),
        keymap.of([...defaultKeymap, ...historyKeymap]),
        numbers.of(getLineNumbers(initial)),
        wrap.of(getWrap(initial)),
        theme,
        EditorView.contentAttributes.of({ 'aria-label': 'Text' }),
        EditorView.updateListener.of((update) => {
          if (update.docChanged) onEdit()
        }),
      ],
    }),
  })
  return {
    view,
    document: {
      getLines: () => view.state.doc.toJSON(),
      getText: () => view.state.doc.toString(),
      replace: (next) =>
        view.dispatch({ changes: { from: 0, to: view.state.doc.length, insert: next } }),
    },
    applySettings: (next) =>
      view.dispatch({
        effects: [numbers.reconfigure(getLineNumbers(next)), wrap.reconfigure(getWrap(next))],
      }),
    destroy: () => view.destroy(),
  }
}
