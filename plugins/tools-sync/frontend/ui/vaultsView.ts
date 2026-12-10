import { defineComponent, h, ref } from 'vue'
import type { PluginUi } from '@numen/plugin-sdk'
import type { StatusStore } from '../model/statusStore'
import GetVaultDialog from './GetVaultDialog.vue'
import VaultsView from './VaultsView.vue'

export function createVaultsView(
  host: { readonly ui: PluginUi },
  store?: Pick<StatusStore, 'change' | 'refresh'> | undefined,
) {
  const knownRowCount = ref(1)
  const getVault = (remoteId: string): void => {
    const dialog = host.ui.dialogs?.open({
      component: GetVaultDialog,
      props: { remoteId, store, onClose: () => dialog?.close() },
    })
  }
  return defineComponent({
    name: 'VaultsView',
    inheritAttrs: false,
    setup: () => () => h(VaultsView, { getVault, knownRowCount, store }),
  })
}
