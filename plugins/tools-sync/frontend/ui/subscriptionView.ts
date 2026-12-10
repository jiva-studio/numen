import { defineComponent, h } from 'vue'
import type { PluginIdentity, PluginSettings, PluginUi } from '@numen/plugin-sdk'
import type { AccountClient } from '../api/account'
import { createSaveFile } from '../api/saveFile'
import type { StatusStore } from '../model/statusStore'
import SubscriptionCard from './SubscriptionCard.vue'

const MOBILE_TARGET = 'mobile.app'

/**
 * The clients and the status store the card reads. The status carries hasIdentity, and the card clears the account
 * when the identity is deleted. openSettings opens the settings of the plugin.
 */
export interface SubscriptionViewServices {
  readonly accountClient: AccountClient
  readonly syncStatus: StatusStore
  readonly openSettings?: (() => void) | undefined
}

export function createSubscriptionView(
  plugin: {
    readonly settings: PluginSettings
    readonly identity: Pick<PluginIdentity, 'openExternal' | 'legal' | 'target'>
  },
  host: { readonly ui: PluginUi },
  services: SubscriptionViewServices,
) {
  const { accountClient, syncStatus, openSettings } = services
  const saveFile = createSaveFile(host.ui.dialogs)
  return defineComponent({
    name: 'SubscriptionView',
    inheritAttrs: false,
    setup: () => () =>
      h(SubscriptionCard, {
        openExternal: plugin.identity.openExternal,
        isPurchaseBlocked: plugin.identity.target === MOBILE_TARGET,
        legal: plugin.identity.legal,
        settings: plugin.settings,
        accountClient,
        hasIdentity: () => syncStatus.change.value?.status.hasIdentity,
        saveFile,
        openSettings,
        syncStatus,
      }),
  })
}
