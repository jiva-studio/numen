import type { SlotHost } from '@numen/plugin-sdk'
import type { DictationStatus, Keyboard, Timer } from '@numen/mobile-ui'
import type { FileApi } from '@/entities/file'
import type { IdentityApi } from '@/entities/identity'
import type { NoteApi, NoteRequest, RecentStorage } from '@/entities/note'
import type { PluginHealthApi } from '@/entities/plugin-health'
import type { SubscriptionApi } from '@/entities/subscription'
import type { UsageApi } from '@/entities/usage'
import type { Vault, VaultApi, WatchVaultChanges } from '@/entities/vault'
import type { Agent, ChatHistoryApi } from '@/features/agent-chat'
import type { FileTextApi } from '@/features/file-text'
import type { StartedPlugins } from '../NotePage/NotePage.types'

/** What the home screen takes of the device: its timer, its keyboard, and where the recent notes are kept. */
interface HomeDevice {
  readonly timer: Timer
  readonly keyboard: Keyboard
  readonly storage: RecentStorage
  readonly dictation?: DictationStatus
  readonly isSimpleTabTransition?: boolean
}

/**
 * What the sheet of vaults reads: the vaults of the phone, the health items of the plugins, the usage of the
 * allowance, and the subscription.
 */
interface VaultMenu {
  readonly vaults: VaultApi
  readonly health: PluginHealthApi
  readonly usage: UsageApi
  readonly subscription: SubscriptionApi
}

/** What the home screen is drawn from: the vault the core opened and the calls that read and change it. */
export interface HomeScreenProps {
  readonly vault: Vault
  readonly notes: NoteApi
  readonly files: FileApi & { readonly text: FileTextApi }
  readonly menu: VaultMenu
  readonly identity: IdentityApi
  /** The slots the plugins fill, none where no plugin runs. */
  readonly slots?: SlotHost | undefined
  /** The plugin tab a plugin last asked to open. */
  readonly requestedTab?: { readonly tab: string } | null
  readonly watchVault: WatchVaultChanges
  readonly device: HomeDevice
  readonly agent: Agent & {
    readonly createChatHistory: () => ChatHistoryApi
  }
  readonly plugins: StartedPlugins
  readonly requested?: NoteRequest | null
  readonly plexPath?: string | null
}
