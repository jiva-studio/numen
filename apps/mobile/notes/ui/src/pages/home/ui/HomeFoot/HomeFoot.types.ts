import type { Keyboard, Timer } from '@numen/mobile-ui'
import type { VaultFile } from '@/entities/file'
import type { Vault } from '@/entities/vault'

/** An answer of the agent shown above the bar: its text, and whether what it did can be undone. */
interface FootAnswer {
  readonly text: string
  readonly canUndo: boolean
}

/** The page open over the views, if any, and whether its note is being edited. */
export interface FootPage {
  readonly kind: 'none' | 'note' | 'chat' | 'sync'
  readonly isEditing: boolean
}

/** What the foot of the home screen is drawn from. */
export interface HomeFootProps {
  readonly vault: Vault
  readonly files: readonly VaultFile[]
  readonly downloading: string
  readonly answer: FootAnswer | null
  readonly page: FootPage
  readonly timer: Timer
  readonly keyboard: Keyboard
  /** The focus of the plex, which a note made from search is linked to; empty while there is none. */
  readonly from: string
}
