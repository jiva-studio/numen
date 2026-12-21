import type { DictationStatus, Keyboard, Timer } from '@numen/mobile-ui'
import type { FileApi } from '@/entities/file'
import type { IdentityApi } from '@/entities/identity'
import type { NoteApi, RecentStorage } from '@/entities/note'
import type { Vault, VaultApi, WatchVaultChanges } from '@/entities/vault'
import type { Agent, Chat } from '@/features/agent-chat'
import type { FileTextApi } from '@/features/file-text'
import type { PluginHealthApi } from '@/features/plugin-health'

/** What the home screen takes of the device: its timer, its keyboard, and where the recent notes are kept. */
interface HomeDevice {
  readonly timer: Timer
  readonly keyboard: Keyboard
  readonly storage: RecentStorage
  readonly dictation?: DictationStatus
  readonly isSimpleTabTransition?: boolean
}

/** What the sheet of vaults reads: the vaults of the phone and the health items of the plugins. */
interface VaultMenu {
  readonly vaults: VaultApi
  readonly health: PluginHealthApi
}

/** What another part of the app asks of the home screen: to open a note, or to ask the title of a new one. */
export type HomeRequest = { readonly path: string } | { readonly isNewNote: true }

/** What the home screen is drawn from: the vault the core opened and the calls that read and change it. */
export interface HomeScreenProps {
  readonly vault: Vault
  readonly notes: NoteApi
  readonly files: FileApi & { readonly text: FileTextApi }
  readonly menu: VaultMenu
  readonly identity: IdentityApi
  readonly watchVault: WatchVaultChanges
  readonly device: HomeDevice
  readonly agent: Agent
  readonly chats?: readonly Chat[]
  readonly requested?: HomeRequest | null
  readonly plexPath?: string | null
}
