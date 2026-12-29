/** The vaults a plugin reads on the phone: the one open, which the plugin cannot switch from. */
import { watch } from 'vue'
import type { VaultsHost, VaultSummary } from '@numen/plugin-sdk'

export function createPhoneVaults(getVault: () => VaultSummary): VaultsHost {
  const getState = () => {
    const { id, name } = getVault()
    const current = { id, name }
    return { vaults: [current], current }
  }
  return {
    getState,
    watch: (handler) => {
      const stop = watch(
        () => getVault().id,
        () => handler(getState()),
        { immediate: true },
      )
      return { dispose: stop }
    },
    switchTo: () => Promise.reject(new Error('a plugin does not switch the vault of the phone')),
  }
}
