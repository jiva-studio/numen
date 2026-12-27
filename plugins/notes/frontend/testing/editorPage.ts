/**
 * The editor of a note as a test of a page around it reaches it: the Markdown it holds, typing in it and a tap on a
 * link. `page` is an element the editor is drawn in.
 */
import './noLayout'
import { EditorView } from '@codemirror/view'
import { forceParsing } from '@codemirror/language'

function findText(page: HTMLElement): HTMLElement | null {
  const panes = [...page.querySelectorAll('[data-plugin-id]')]
  for (const root of [page, ...panes.map((pane) => pane.shadowRoot)]) {
    const text = root?.querySelector<HTMLElement>('.cm-content')
    if (text) return text
  }
  return null
}

/** The element that holds the text of the note and takes the keyboard. */
export function getTextElement(page: HTMLElement): HTMLElement {
  const text = findText(page)
  if (!text) throw new Error('the note page draws no editor')
  return text
}

/** The elements around the text of the note, from the text out to `page`. */
export function getElementsAroundText(page: HTMLElement): readonly HTMLElement[] {
  const around: HTMLElement[] = []
  let node: Node | null = getTextElement(page).parentNode
  while (node && node !== page) {
    if (node instanceof HTMLElement) around.push(node)
    node = node instanceof ShadowRoot ? node.host : node.parentNode
  }
  return around
}

function getView(page: HTMLElement): EditorView {
  const view = EditorView.findFromDOM(getTextElement(page))
  if (!view) throw new Error('the text of the note belongs to no editor')
  return view
}

export const readMarkdown = (page: HTMLElement): string => getView(page).state.doc.toString()

/** The text a person sees, a line of the page to a line. */
export function readDrawnText(page: HTMLElement): string {
  const view = getView(page)
  forceParsing(view, view.state.doc.length, 5000)
  return [...view.contentDOM.querySelectorAll('.cm-line')]
    .map((line) => line.textContent)
    .join('\n')
}

export const isEditable = (page: HTMLElement): boolean =>
  getView(page).contentDOM.getAttribute('contenteditable') === 'true'

/** Types `text` over the whole note. */
export function writeMarkdown(page: HTMLElement, text: string): void {
  const view = getView(page)
  if (!isEditable(page)) throw new Error('the note is not editable')
  view.dispatch({
    changes: { from: 0, to: view.state.doc.length, insert: text },
    userEvent: 'input.type',
  })
}

/** Writes a line of the page as the keyboard does while it composes a word. */
export function composeLine(page: HTMLElement, index: number, text: string): void {
  const { contentDOM } = getView(page)
  const node = contentDOM.querySelectorAll('.cm-line').item(index).firstChild
  if (!(node instanceof Text)) throw new Error(`line ${index} has no text`)
  node.data = text
  contentDOM.ownerDocument.getSelection()?.collapse(node, text.length)
}

export const sendComposition = (
  page: HTMLElement,
  type: 'compositionstart' | 'compositionend',
): void => {
  getView(page).contentDOM.dispatchEvent(new CompositionEvent(type, { bubbles: true }))
}

/** Taps the link drawn with the words `words`. A test document has no layout, so the editor gets the place. */
export function tapLink(page: HTMLElement, words: string): void {
  const view = getView(page)
  const link = [...view.contentDOM.querySelectorAll('.cm-link, .cm-wikilink')].find((one) =>
    one.textContent.includes(words),
  )
  if (!link) throw new Error(`the note page draws no link ${words}`)
  const place = view.posAtDOM(link, 0) + link.textContent.indexOf(words) + 1
  view.posAtCoords = () => place
  for (const type of ['mousedown', 'mouseup', 'click'])
    link.dispatchEvent(
      new MouseEvent(type, {
        bubbles: true,
        cancelable: true,
        detail: 1,
        clientX: 40,
        clientY: 20,
      }),
    )
}
