import type { Keyboard, Timer } from '@numen/mobile-ui'
import type { FileApi, TextSearch } from '@/entities/file'
import type { IdentityApi } from '@/entities/identity'
import type { NoteApi, RecentStorage } from '@/entities/note'
import type { Vault, VaultApi, WatchVaultChanges } from '@/entities/vault'
import type { Ask, Chat } from '@/features/agent-chat'

/** What the home screen takes of the device: its timer, its keyboard, and where the recent notes are kept. */
interface HomeDevice {
  readonly timer: Timer
  readonly keyboard: Keyboard
  readonly storage: RecentStorage
}

/** What the home screen is drawn from: the vault the core opened and the calls that read and change it. */
export interface HomeScreenProps {
  readonly vault: Vault
  readonly notes: NoteApi
  readonly files: FileApi
  readonly textSearch: TextSearch
  readonly vaults: VaultApi
  readonly identity: IdentityApi
  readonly watchVault: WatchVaultChanges
  readonly device: HomeDevice
  readonly ask?: Ask
  readonly chats?: readonly Chat[]
  readonly requested?: { readonly path: string } | null
  readonly plexPath?: string | null
}
