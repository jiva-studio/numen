import { defineComponent, h } from 'vue'
import type { PluginIdentity, PluginSettings, PluginUi } from '@numen/plugin-sdk'
import {
  createSaveFile,
  DeleteCloudDataDialog,
  useAccountData,
  type AccountClient,
} from '../account'
import { SubscriptionCard } from '../subscription'
import type { SubscriptionRole } from '../types'
import type { StatusStore } from '../vaults'
import './settings.css'

const MOBILE_TARGET = 'mobile.notes'

/**
 * The clients and the status store the card reads. The status carries hasIdentity, and the card clears the account
 * when the identity is deleted. openSettings opens the settings of the plugin.
 */
export interface SubscriptionViewServices {
  readonly accountClient: AccountClient
  readonly syncStatus: StatusStore
  readonly openSettings?: (() => void) | undefined
  readonly requireBackup?: ((action: () => Promise<unknown>) => Promise<void>) | undefined
}

export function createSubscriptionView(
  plugin: {
    readonly settings: PluginSettings
    readonly identity: Pick<PluginIdentity, 'openExternal' | 'legal' | 'target'>
  },
  host: { readonly ui: PluginUi },
  services: SubscriptionViewServices,
) {
  const { accountClient, syncStatus, openSettings, requireBackup } = services
  const saveFile = createSaveFile(host.ui.dialogs)
  return defineComponent({
    name: 'SubscriptionView',
    inheritAttrs: false,
    setup: () => {
      const accountData = useAccountData({ client: accountClient, saveFile })
      return () =>
        h(
          SubscriptionCard,
          {
            openExternal: plugin.identity.openExternal,
            isPurchaseBlocked: plugin.identity.target === MOBILE_TARGET,
            legal: plugin.identity.legal,
            settings: plugin.settings,
            accountData,
            hasIdentity: () => syncStatus.change.value?.status.hasIdentity,
            requireBackup,
            openSettings,
            syncStatus,
          },
          {
            'delete-dialog': (slotProps: {
              role: SubscriptionRole | undefined
              onConfirm: () => void
              onCancel: () => void
            }) => h(DeleteCloudDataDialog, slotProps),
          },
        )
    },
  })
}
