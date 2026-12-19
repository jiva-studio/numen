import type { LegalDocument, PluginIdentity, PluginSettings } from '@numen/plugin-sdk'
import type { AccountData } from '../../types'
import type { SubscriptionClient } from '../api/subscription'
import type { UseSubscriptionOptions } from '../model/subscription'

export interface SubscriptionCardProps {
  client?: SubscriptionClient | undefined
  accountData?: AccountData | undefined
  openExternal: PluginIdentity['openExternal']
  isPurchaseBlocked?: boolean | undefined
  legal?: readonly LegalDocument[] | undefined
  now?: (() => Date) | undefined
  settings?: Pick<PluginSettings, 'get' | 'onChange'> | undefined
  openSettings?: (() => void) | undefined
  refreshMs?: UseSubscriptionOptions['refreshMs']
  syncStatus?: UseSubscriptionOptions['syncStatus']
  hasIdentity?: UseSubscriptionOptions['hasIdentity']
  requireBackup?: ((action: () => Promise<unknown>) => Promise<void>) | undefined
}
