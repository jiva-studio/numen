import type { Timer } from '@numen/mobile-ui'
import type { IdentityApi } from '@/entities/identity'
import type { SearchSettingsApi } from '@/entities/semantic-search'
import type { SyncApi } from '@/entities/synced-vault'
import type { useDictationLanguage } from '@/features/dictation'
import type { useTabTransition } from '@/features/tab-transition'
import type { RecoveryWordsApi } from '@/shared/api/recoveryWords'

export interface AppSettingsProps {
  identity: IdentityApi
  sync: SyncApi
  words: RecoveryWordsApi
  language: ReturnType<typeof useDictationLanguage>
  search: SearchSettingsApi
  timer: Timer
  tabTransition: ReturnType<typeof useTabTransition>
  isDictationOpen: boolean
}
