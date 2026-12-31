import type { AgentLock, DictationStatus, Keyboard } from '@numen/mobile-ui'
import type { TextSearchHits, VaultFile } from '@/entities/file'
import type { Vault } from '@/entities/vault'
import type { ShownChatAnswer } from '@/features/agent-chat'
import type { SearchGroups } from '../SearchResults/SearchGroups.types'

/** The page open over the views, if any, and whether its note is being edited. */
interface FootPage {
  readonly kind: 'none' | 'note' | 'recording' | 'chat' | 'tab' | 'sync'
  readonly isEditing: boolean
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

/**
 * The excerpts a search found in the text of the files, whether that search still runs, the path of the file that is
 * downloaded now, empty when none is, and the note the search offers to make.
 */
interface FootTextSearch {
  readonly hits: TextSearchHits
  readonly groups?: SearchGroups
  readonly isPending: boolean
  readonly downloading: string
  readonly newNote: FootNewNote
}

/**
 * The permission to send data to AI companies: whether the card asks for it, who receives the chats, what the message field
 * has to ask it for, and whether the system asks for the microphone after Allow.
 */
interface FootPermission {
  readonly isAsking: boolean
  readonly receiver: string
  readonly lock: AgentLock
  readonly hasMicrophonePrompt: boolean
}

/** What the foot of the home screen is drawn from. */
export interface HomeFootProps {
  readonly vault: Vault
  readonly files: readonly VaultFile[]
  readonly textSearch: FootTextSearch
  readonly answer: ShownChatAnswer | null
  readonly page: FootPage
  readonly device: {
    readonly keyboard: Keyboard
    readonly dictation?: DictationStatus
  }
  readonly permission: FootPermission
}
