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
import './settings.css'

const MOBILE_TARGET = 'mobile.notes'

/**
 * The client of the account data the card reads. openSettings opens the settings of the plugin; requireBackup runs a
 * purchase or the link of a key once the backup of the identity is made.
 */
export interface SubscriptionViewServices {
  readonly accountClient: AccountClient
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
  const { accountClient, openSettings, requireBackup } = services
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
            requireBackup,
            openSettings,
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
