import { defaultKeymap, history, historyKeymap } from '@codemirror/commands'
import { Annotation, Compartment, EditorState, type Extension } from '@codemirror/state'
import {
  drawSelection,
  EditorView,
  highlightActiveLine,
  keymap,
  lineNumbers,
} from '@codemirror/view'
import type { EditorSettings } from '@numen/plugin-sdk'
import { getMonotonicNow } from '@numen/ui'
import { t } from '../../lib/t'

/** The text an editor shows, with `\n` between its lines. */
interface TextDocument {
  getText(): string
  /** Whether the keyboard composes a word, which a change of the text would cut. */
  isComposing(): boolean
  /** Shows another text, which is no edit of the person. */
  replace(text: string): void
}

/** A plain text editor over one element, and the text in it. */
export interface TextView {
  readonly view: EditorView
  readonly document: TextDocument
  applySettings(settings: EditorSettings): void
  destroy(): void
}

/** The keyboard writes its last characters shortly after it reports the end of a composition. */
const COMPOSITION_TAIL_MS = 50

const textReplacement = Annotation.define<boolean>()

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
  let composedAt = Number.NEGATIVE_INFINITY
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
        EditorView.contentAttributes.of(() => ({ 'aria-label': t('editor.name') })),
        EditorView.domEventHandlers({
          compositionend: () => {
            composedAt = getMonotonicNow()
          },
        }),
        EditorView.updateListener.of((update) => {
          const isReplaced = update.transactions.some((one) => one.annotation(textReplacement))
          if (update.docChanged && !isReplaced) onEdit()
        }),
      ],
    }),
  })
  return {
    view,
    document: {
      getText: () => view.state.doc.toString(),
      isComposing: () =>
        view.compositionStarted || getMonotonicNow() - composedAt < COMPOSITION_TAIL_MS,
      replace: (next) =>
        view.dispatch({
          changes: { from: 0, to: view.state.doc.length, insert: next },
          annotations: textReplacement.of(true),
        }),
    },
    applySettings: (next) =>
      view.dispatch({
        effects: [numbers.reconfigure(getLineNumbers(next)), wrap.reconfigure(getWrap(next))],
      }),
    destroy: () => view.destroy(),
  }
}
