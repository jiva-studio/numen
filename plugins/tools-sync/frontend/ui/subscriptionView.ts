import { defineComponent, h } from 'vue'
import type { PluginIdentity, PluginSettings, PluginUi } from '@numen/plugin-sdk'
import type { AccountClient } from '../api/account'
import { createSaveFile } from '../api/saveFile'
import SubscriptionCard from './SubscriptionCard.vue'

const MOBILE_TARGET = 'mobile.app'

/** The account of the card: its client, and whether this device has an identity as the status of the sync says it. */
interface CardAccount {
  readonly client: AccountClient
  readonly hasIdentity: () => boolean | undefined
}

export function createSubscriptionView(
  plugin: {
    readonly settings: PluginSettings
    readonly identity: Pick<PluginIdentity, 'openExternal' | 'legal' | 'target'>
  },
  host: { readonly ui: PluginUi },
  account: CardAccount,
  openSettings?: (() => void) | undefined,
) {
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
        accountClient: account.client,
        hasIdentity: account.hasIdentity,
        saveFile,
        openSettings,
      }),
  })
}
