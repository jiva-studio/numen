import type { PaletteItemId } from '../lib/item'
import type { Keystroke } from '@numen/ui'
import type { PaletteGroup } from '../lib/item'
import type { PaletteMultiProps } from '../lib/multi'
import type { PaletteWords } from '../lib/words'

export interface PaletteProps {
  groups?: readonly PaletteGroup[]
  isOpen?: boolean
  isBusy?: boolean
  words?: PaletteWords
  step?: string
  opensOn?: string
  from?: HTMLElement | null
  to?: string | HTMLElement
  actionKey?: Keystroke
  multi?: PaletteMultiProps | undefined
}

export interface PaletteEvents {
  /**
   * An item was chosen with the requested action. Both identifiers belong to
   * the caller and are returned unchanged.
   */
  (event: 'choose', item: string, action: string): void
  /**
   * The item highlighted by the keyboard, emitted whenever it changes. When the
   * list changes under the keyboard, it is emitted once after the list settles.
   */
  (event: 'light', item: PaletteItemId): void
  /**
   * Backspace was pressed in an empty field. The caller keeps the steps and
   * decides what going back means.
   */
  (event: 'back'): void
  /** In the multiple step, a row was asked to be checked or unchecked. */
  (event: 'toggle', id: string): void
  /** In the multiple step, the row that creates an item was chosen, with the text as typed. */
  (event: 'create', text: string): void
  /** Enter was pressed with no row to choose; the text is as typed. */
  (event: 'submit', text: string): void
  /** Requests that the palette close. */
  (event: 'dismiss'): void
}
