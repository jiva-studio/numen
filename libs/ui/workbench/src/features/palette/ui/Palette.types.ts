import type { Keystroke } from '@numen/ui'
import type { ActionWords } from '../lib/actions'
import type { PaletteGroup } from '../lib/item'
import type { PaletteMultiProps } from '../lib/multi'

/**
 * The words the palette is drawn with: `name` names it, `placeholder` is shown in the empty field, `heading` is the
 * question above the field, `crumb` the step the field is on, and `actions` the words of the action panel.
 */
export interface PaletteWords {
  name?: string
  placeholder?: string
  heading?: string | undefined
  crumb?: string
  actions?: ActionWords
}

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
