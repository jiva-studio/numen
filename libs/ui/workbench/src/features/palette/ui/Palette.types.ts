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

