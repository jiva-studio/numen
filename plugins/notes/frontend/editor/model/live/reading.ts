/**
 * What a touch does in a text that is only read: a tap opens the link it hits or clears the selection, and a long press
 * selects a word.
 */
import { doc } from '@numen/ui'
import { EditorSelection } from '@codemirror/state'
import { EditorView, ViewPlugin, type PluginValue } from '@codemirror/view'
import { getLinkAddressAt } from '../../lib/extensions/address'
import { addressOpener } from '../../lib/outside'

const LINKS = '.cm-link, .cm-wikilink'
const TABLE = '.cm-table'

/** How far the pointer may move, in pixels, and still tap. */
const TAP_RADIUS = 10

interface Point {
  readonly clientX: number
  readonly clientY: number
}

/** The place of the last press, until the click it ends in. */
interface Press extends PluginValue {
  start: Point | null
}

const isReading = (view: EditorView): boolean => !view.state.facet(EditorView.editable)

const isTap = (start: Point | null, event: MouseEvent): boolean =>
  start !== null &&
  !event.metaKey &&
  !event.ctrlKey &&
  Math.hypot(start.clientX - event.clientX, start.clientY - event.clientY) <= TAP_RADIUS

const getBrowserSelection = (view: EditorView): Selection | null => {
  // Chromium tells a selection inside a shadow root by that root only, and other browsers have no such method.
  const root = view.root as Partial<Pick<Document, 'getSelection'>>
  return root.getSelection ? root.getSelection() : doc.getSelection()
}

const isAnySelected = (view: EditorView): boolean =>
  !view.state.selection.main.empty || String(getBrowserSelection(view) ?? '') !== ''

const clearSelection = (view: EditorView): void => {
  getBrowserSelection(view)?.removeAllRanges()
  view.dispatch({ selection: EditorSelection.cursor(view.state.selection.main.head) })
}

const isInTable = (node: Node | null | undefined): boolean =>
  (node instanceof Element ? node : node?.parentElement)?.closest(TABLE) != null

const isTableCut = (view: EditorView): boolean => {
  const selection = getBrowserSelection(view)
  return isInTable(selection?.anchorNode) || isInTable(selection?.focusNode)
}

/**
 * Clears the selection on a tap, and leaves the copy of a part of a table to the browser. The listeners are on the text,
 * since a table keeps its events from the editor.
 */
const touchedSelection = ViewPlugin.define((view) => {
  const text = view.contentDOM
  let start: Point | null = null

  const onTouchStart = (event: TouchEvent): void => {
    if (!isReading(view)) return
    // CodeMirror writes its selection over that of an unfocused text without a tab index, which closes the handles.
    text.tabIndex = 0
    start = isAnySelected(view) ? (event.touches[0] ?? null) : null
  }

  const onClick = (event: MouseEvent): void => {
    const isClearing = isReading(view) && isTap(start, event)
    start = null
    if (!isClearing) return
    event.preventDefault()
    event.stopPropagation()
    clearSelection(view)
  }

  const onCopy = (event: ClipboardEvent): void => {
    if (isReading(view) && isTableCut(view)) event.stopPropagation()
  }

  text.addEventListener('touchstart', onTouchStart, { capture: true, passive: true })
  text.addEventListener('click', onClick, true)
  text.addEventListener('copy', onCopy, true)
  return {
    destroy: () => {
      text.removeEventListener('touchstart', onTouchStart, true)
      text.removeEventListener('click', onClick, true)
      text.removeEventListener('copy', onCopy, true)
    },
  }
})

function rememberPress(this: Press, event: MouseEvent): void {
  this.start = event
}

function openTappedLink(this: Press, event: MouseEvent, view: EditorView): boolean {
  const { start } = this
  this.start = null
  if (!isReading(view) || !isTap(start, event) || !view.state.selection.main.empty) return false

  const link = event.target instanceof Element ? event.target.closest(LINKS) : null
  const address = link && getLinkAddressAt(view.state, view.posAtDOM(link))
  if (address === null) return false
  view.state.facet(addressOpener)(address)
  return true
}

function selectTouchedPlace(event: TouchEvent, view: EditorView): void {
  const touch = event.touches[0]
  if (!isReading(view) || !touch || !view.state.selection.main.empty) return
  const pos = view.posAtCoords({ x: touch.clientX, y: touch.clientY }, false)
  view.dispatch({ selection: EditorSelection.cursor(pos), userEvent: 'select.pointer' })
}

function rejectFocus(_event: FocusEvent, view: EditorView): void {
  if (isReading(view)) view.contentDOM.blur()
}

const touchedLinks = ViewPlugin.define((): Press => ({ start: null }), {
  eventHandlers: {
    mousedown: rememberPress,
    click: openTappedLink,
    touchstart: selectTouchedPlace,
    focus: rejectFocus,
  },
})

export const reading = [touchedSelection, touchedLinks]
