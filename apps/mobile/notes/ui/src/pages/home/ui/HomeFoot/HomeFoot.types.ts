import type { Keyboard, Timer } from '@numen/mobile-ui'
import type { VaultFile } from '@/entities/file'
import type { Vault } from '@/entities/vault'

/** An answer of the agent shown above the bar: its text, and whether what it did can be undone. */
export interface FootAnswer {
  readonly text: string
  readonly canUndo: boolean
}

/** What the foot of the home screen is drawn from. */
export interface HomeFootProps {
  readonly vault: Vault
  readonly files: readonly VaultFile[]
  readonly downloading: string
  readonly answer: FootAnswer | null
  readonly hasPage: boolean
  readonly isNote: boolean
  readonly isEditing: boolean
  readonly isPinned: boolean
  readonly timer: Timer
  readonly keyboard: Keyboard
}
