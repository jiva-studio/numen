import type { Keyboard, Timer } from '@numen/mobile-ui'
import type { FileApi } from '@/entities/file'
import type { IdentityApi } from '@/entities/identity'
import type { NoteApi } from '@/entities/note'
import type { Vault, VaultApi, WatchVaultChanges } from '@/entities/vault'
import type { Ask, Chat } from '@/features/agent-chat'

/** What the home screen is drawn from: the vault the core opened and the calls that read and change it. */
export interface HomeScreenProps {
  readonly vault: Vault
  readonly notes: NoteApi
  readonly files: FileApi
  readonly vaults: VaultApi
  readonly identity: IdentityApi
  readonly watchVault: WatchVaultChanges
  readonly ask?: Ask
  readonly chats?: readonly Chat[]
  readonly requested?: { readonly path: string } | null
  /** The focus of the plex, which a note made from its search is linked to. */
  readonly focusPath?: string | null
  readonly timer?: Timer
  readonly keyboard?: Keyboard
}
