import type { DictationStatus, Keyboard, Timer } from '@numen/mobile-ui'
import type { Result } from '@numen/result'
import type { AiPermissionApi } from '@/entities/ai-permission'
import type { FileApi } from '@/entities/file'
import type { IdentityApi } from '@/entities/identity'
import type { NoteApi, NoteRequest, RecentStorage } from '@/entities/note'
import type { PluginHealthApi } from '@/entities/plugin-health'
import type { SubscriptionApi } from '@/entities/subscription'
import type { UsageApi } from '@/entities/usage'
import type { SyncApi } from '@/entities/synced-vault'
import type { Vault, VaultApi, WatchVaultChanges } from '@/entities/vault'
import type { Agent, ChatHistoryApi } from '@/features/agent-chat'
import type { FeedbackApi } from '@/features/feedback'
import type { FileTextApi } from '@/features/file-text'
import type { StartedPlugins } from '../NotePage/NotePage.types'

/**
 * What the home screen takes of the device: its timer, its keyboard, where the recent notes are kept, the dictation with
 * the reason the last one failed and the last one refused without the permission of the AI services, whether the system
 * has still to ask for the microphone, and the last request for the page of the subscription, which opens for each new one.
 */
interface HomeDevice {
  readonly timer: Timer
  readonly keyboard: Keyboard
  readonly storage: RecentStorage
  readonly dictation?: DictationStatus
  readonly dictationError?: string | null
  readonly refusedDictation?: object | null
  readonly isMicrophoneUndecided?: () => Promise<boolean>
  readonly isSimpleTabTransition?: boolean
  readonly subscriptionRequest?: object | null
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

/**
 * What the home screen is drawn from: the vault the core opened, the calls that read and change it, and the agent with
 * the permission it needs, the clipboard its replies are copied to and where the feedback on them goes.
 */
export interface HomeScreenProps {
  readonly vault: Vault
  readonly notes: NoteApi
  readonly files: FileApi & {
    readonly text: FileTextApi
    readonly syncStatus: Pick<SyncApi, 'watchStatus'>
  }
  readonly menu: VaultMenu
  readonly identity: IdentityApi
  readonly watchVault: WatchVaultChanges
  readonly device: HomeDevice
  readonly agent: Agent & {
    readonly createChatHistory: () => ChatHistoryApi
    readonly permission: AiPermissionApi
    readonly copyText: (text: string) => Promise<Result<undefined, string>>
    readonly feedback: FeedbackApi
  }
  readonly plugins: StartedPlugins
  readonly requested?: NoteRequest | null
  readonly plexPath?: string | null
}
