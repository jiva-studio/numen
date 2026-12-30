import type { Component, ShallowRef } from 'vue'
import type { Timer } from '@numen/mobile-ui'
import type { ScannerCamera } from '@numen/ui'
import type { AiPermissionApi } from '@/entities/ai-permission'
import type { IdentityApi } from '@/entities/identity'
import type { SearchSettingsApi } from '@/entities/semantic-search'
import type { SyncApi, SyncedData, VaultSync } from '@/entities/synced-vault'
import type { Vault, VaultApi } from '@/entities/vault'
import type { useAppLanguage } from '@/features/app-language'
import type { ChatSettingsApi } from '@/features/agent-chat'
import type { PlanChoice, StorePurchases } from '@/features/store-purchase'
import type { SettingsState } from '@/features/settings-state'
import type { useTabTransition } from '@/features/tab-transition'
import type { RecoveryWordsApi } from '@/shared/api/recoveryWords'
import type { PluginSettingsApi } from '@/entities/plugin-settings'
import type { PluginHealthApi } from '@/entities/plugin-health'
import type { CloudDataApi } from '@/entities/cloud-data'
import type { HistoryDataApi } from '@/features/history-data'
import type { SubscriptionApi } from '@/entities/subscription'
import type { ThemeSource } from '@/entities/theme'
import type { UsageApi } from '@/entities/usage'

/**
 * What the settings of the phone read and change, what they showed last (`state`), the opener of a web page in the
 * browser of the phone, the window that shows the vault the core opened or renamed, the addresses of the terms and the privacy
 * policy of Numen Account, the purchases in the store of the phone, the plan chosen on the page of the app there, the usage of the allowance, the permission of the AI services, the health items of the plugins, the camera that reads the QR code of another device, the one
 * of the phone when none is given, and the previews a setting may name, drawn above the options of its sheet.
 */
export interface SettingsApis {
  readonly state: SettingsState
  readonly identity: IdentityApi
  readonly sync: SyncApi
  readonly vaultSync: VaultSync
  readonly syncedData: SyncedData
  readonly vaults: VaultApi
  readonly words: RecoveryWordsApi
  readonly settings: PluginSettingsApi
  readonly subscription: SubscriptionApi
  readonly purchases: StorePurchases
  readonly chosenPlan: ShallowRef<PlanChoice | null>
  readonly cloudData: CloudDataApi
  readonly search: SearchSettingsApi
  readonly chatSettings: ChatSettingsApi
  readonly historyData: HistoryDataApi
  readonly timer: Timer
  readonly tabTransition: ReturnType<typeof useTabTransition>
  readonly appLanguage: ReturnType<typeof useAppLanguage>
  readonly themes?: ThemeSource
  readonly openLink: (url: string) => void
  readonly onVaultOpen: (vault: Vault) => void
  readonly onVaultRename: (vault: Vault) => void
  readonly legal: { readonly terms: string; readonly privacy: string }
  readonly usage: UsageApi
  readonly aiPermission: AiPermissionApi
  readonly health: PluginHealthApi
  readonly camera?: ScannerCamera
  readonly previews?: Readonly<Partial<Record<string, Component>>>
}
