import { defineComponent, h } from 'vue'
import type { HostServices, PluginContext } from '@numen/plugin-sdk'
import type { AccountClient } from '../api/account'
import { createSaveFile } from '../api/saveFile'
import SubscriptionCard from './SubscriptionCard.vue'

const MOBILE_TARGET = 'mobile.app'

export function createSubscriptionView(
  plugin: Pick<PluginContext, 'settings'> & {
    identity: Pick<PluginContext['identity'], 'openExternal' | 'legal' | 'target'>
  },
  host: Pick<HostServices, 'ui'>,
  accountClient: AccountClient,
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
        accountClient,
        saveFile,
        openSettings,
      }),
  })
}
