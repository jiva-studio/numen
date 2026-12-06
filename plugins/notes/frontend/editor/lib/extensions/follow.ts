import { EditorView } from '@codemirror/view'
import { getLinkAddressAt } from './address'
import { addressOpener } from '../outside'

interface ClickAt {
  readonly metaKey: boolean
  readonly ctrlKey: boolean
  readonly clientX: number
  readonly clientY: number
}

function openLinkOnModifiedClick(event: ClickAt, view: EditorView): boolean {
  if (!event.metaKey && !event.ctrlKey) return false
  const pos = view.posAtCoords({ x: event.clientX, y: event.clientY })
  if (pos === null) return false

  const targetAddress = getLinkAddressAt(view.state, pos)
  if (targetAddress === null) return false
  view.state.facet(addressOpener)(targetAddress)
  return true
}

/** Handles ctrl/cmd click on links to open their destination addresses. */
export const follow = EditorView.domEventHandlers({ mousedown: openLinkOnModifiedClick })
