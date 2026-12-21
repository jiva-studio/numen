import type { Timer } from '@numen/mobile-ui'
import type { IdentityApi } from '@/entities/identity'
import type { SearchSettingsApi } from '@/entities/semantic-search'
import type { SyncApi } from '@/entities/synced-vault'
import type { useDictationLanguage } from '@/features/dictation'
import type { useTabTransition } from '@/features/tab-transition'
import type { RecoveryWordsApi } from '@/shared/api/recoveryWords'
import type { PluginSettingsApi } from '@/entities/plugin-settings'
import type { SubscriptionApi } from '@/entities/subscription'

/** What the settings of the phone read and change, and the opener of a web page in the browser of the phone. */
export interface SettingsApis {
  readonly identity: IdentityApi
  readonly sync: SyncApi
  readonly words: RecoveryWordsApi
  readonly settings: PluginSettingsApi
  readonly subscription: SubscriptionApi
  readonly search: SearchSettingsApi
  readonly timer: Timer
  readonly language: ReturnType<typeof useDictationLanguage>
  readonly tabTransition: ReturnType<typeof useTabTransition>
  readonly openLink: (url: string) => void
}
