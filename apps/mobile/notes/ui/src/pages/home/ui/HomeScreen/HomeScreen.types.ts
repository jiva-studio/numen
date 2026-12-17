import type { Keyboard, SheetSection, Timer } from '@numen/mobile-ui'
import type { Ask, HomeChat, HomeVault } from '../../lib/home'

/** What the home screen is drawn from. */
export interface HomeScreenProps {
  readonly vault: HomeVault
  readonly vaults: readonly SheetSection[]
  readonly chats: readonly HomeChat[]
  readonly ask: Ask
  /** A note something else asked to open, such as a node of the plex. */
  readonly requested?: { readonly path: string } | null
  readonly timer?: Timer
  readonly keyboard?: Keyboard
}
