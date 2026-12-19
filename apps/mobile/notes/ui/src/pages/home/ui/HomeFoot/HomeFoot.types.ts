import type { DictationStatus, Keyboard, Timer } from '@numen/mobile-ui'
import type { TextSearchHits, VaultFile } from '@/entities/file'
import type { Vault } from '@/entities/vault'

/** The answer of the agent shown above the bar: the step it runs now, its text, and whether it still works. */
interface FootAnswer {
  readonly step: string
  readonly text: string
  readonly isRunning: boolean
}

/** The page open over the views, if any, and whether its note is being edited. */
export interface FootPage {
  readonly kind: 'none' | 'note' | 'recording' | 'chat' | 'sync'
  readonly isEditing: boolean
}

/** The note a search on the plex offers to make: its title, empty when none, and whether its role is being chosen. */
interface FootNewNote {
  readonly title: string
  readonly isChoosing: boolean
}

/** What the foot of the home screen is drawn from. */
export interface HomeFootProps {
  readonly vault: Vault
  readonly files: readonly VaultFile[]
  readonly textHits: TextSearchHits
  readonly isSearchPending?: boolean
  readonly downloading: string
  readonly answer: FootAnswer | null
  readonly page: FootPage
  readonly device: {
    readonly timer: Timer
    readonly keyboard: Keyboard
    readonly dictation?: DictationStatus
  }
  readonly newNote: FootNewNote
}
