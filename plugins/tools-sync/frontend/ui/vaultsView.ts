import { defineComponent, h, onUnmounted, ref } from 'vue'
import { formatErrorMessage, type PluginUi, type PluginVault } from '@numen/plugin-sdk'
import { GetVaultDialog, VaultsView, type StatusStore } from '../vaults'
import './settings.css'

const CREATE_VAULT = 'app:vault.create'

export function createVaultsView(
  host: { readonly ui: PluginUi; readonly vault: Pick<PluginVault, 'vaults'> },
  store?: Pick<StatusStore, 'change' | 'refresh'> | undefined,
) {
  const knownRowCount = ref(1)
  const getVault = (remoteId: string): void => {
    const dialog = host.ui.dialogs?.open({
      component: GetVaultDialog,
      props: { remoteId, store, onClose: () => dialog?.close() },
    })
  }
  const commands = host.ui.commands
  const createVault =
    commands === undefined
      ? undefined
      : (): void => {
          commands
            .run(CREATE_VAULT)
            .catch((error: unknown) => host.ui.notices.show(formatErrorMessage(error), 'error'))
        }
  return defineComponent({
    name: 'VaultsView',
    inheritAttrs: false,
    setup: () => {
      const vaults = host.vault.vaults
      const hasVault = ref(vaults === undefined || vaults.getState().vaults.length > 0)
      const watching = vaults?.watch((state) => {
        hasVault.value = state.vaults.length > 0
      })
      onUnmounted(() => watching?.dispose())
      return () => h(VaultsView, { getVault, knownRowCount, store, hasVault, createVault })
    },
  })
}
