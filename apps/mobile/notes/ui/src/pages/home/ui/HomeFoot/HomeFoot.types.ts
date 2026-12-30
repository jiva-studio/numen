import type { DictationStatus, Keyboard } from '@numen/mobile-ui'
import type { TextSearchHits, VaultFile } from '@/entities/file'
import type { Vault } from '@/entities/vault'
import type { ReplyAction } from '@/features/agent-chat'
import type { SearchGroups } from '../SearchResults/SearchGroups.types'

/**
 * The answer of the agent shown above the bar: the step it runs now, its text, whether it still works, what the person
 * can do with it, and `note`, the line that says how its undo went.
 */
interface FootAnswer {
  readonly step: string
  readonly text: string
  readonly isRunning: boolean
  readonly actions: readonly ReplyAction[]
  readonly note?: string | undefined
}

/** The page open over the views, if any, and whether its note is being edited. */
interface FootPage {
  readonly kind: 'none' | 'note' | 'recording' | 'chat' | 'tab' | 'sync'
  readonly isEditing: boolean
}

/**
 * The excerpts a search found in the text of the files, whether that search still runs, and the path of the file that is
 * downloaded now, empty when none is.
 */
interface FootTextSearch {
  readonly hits: TextSearchHits
  readonly groups?: SearchGroups
  readonly isPending: boolean
  readonly downloading: string
}

/**
 * The note a search on the plex offers to make: its title, empty when none, whether its role to the note
 * called `linkedTitle` is being chosen, and whether the field was opened by Create note, to ask for the title.
 */
interface FootNewNote {
  readonly title: string
  readonly isChoosing: boolean
  readonly linkedTitle: string
  readonly isNaming: boolean
}

/** What the foot of the home screen is drawn from. */
export interface HomeFootProps {
  readonly vault: Vault
  readonly files: readonly VaultFile[]
  readonly notePaths: ReadonlyMap<string, string>
  readonly textSearch: FootTextSearch
  readonly answer: FootAnswer | null
  readonly page: FootPage
  readonly device: {
    readonly keyboard: Keyboard
    readonly dictation?: DictationStatus
  }
  readonly newNote: FootNewNote
}
