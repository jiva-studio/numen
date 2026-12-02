import { defineComponent, h } from 'vue'
import type { HostServices } from '@numen/plugin-sdk'
import GetVaultDialog from './GetVaultDialog.vue'
import VaultsView from './VaultsView.vue'

export function createVaultsView(host: Pick<HostServices, 'ui'>) {
  const getVault = (remoteId: string): void => {
    const dialog = host.ui.dialogs?.open({
      component: GetVaultDialog,
      props: { remoteId, onClose: () => dialog?.close() },
    })
  }
  return defineComponent({
    name: 'VaultsView',
    inheritAttrs: false,
    setup: () => () => h(VaultsView, { getVault }),
  })
}
