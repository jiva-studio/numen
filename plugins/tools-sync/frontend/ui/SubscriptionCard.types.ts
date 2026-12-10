import type { LegalDocument, PluginIdentity, PluginSettings } from '@numen/plugin-sdk'
import type { AccountClient } from '../api/account'
import type { SubscriptionClient } from '../api/subscription'
import type { SaveFile } from '../api/saveFile'
import type { UseSubscriptionOptions } from '../model/subscription'

export interface SubscriptionCardProps {
  client?: SubscriptionClient | undefined
  accountClient?: AccountClient | undefined
  saveFile?: SaveFile | undefined
  openExternal: PluginIdentity['openExternal']
  isPurchaseBlocked?: boolean | undefined
  legal?: readonly LegalDocument[] | undefined
  now?: (() => Date) | undefined
  settings?: Pick<PluginSettings, 'get' | 'onChange'> | undefined
  openSettings?: (() => void) | undefined
  refreshMs?: UseSubscriptionOptions['refreshMs']
  syncStatus?: UseSubscriptionOptions['syncStatus']
  hasIdentity?: UseSubscriptionOptions['hasIdentity']
}
