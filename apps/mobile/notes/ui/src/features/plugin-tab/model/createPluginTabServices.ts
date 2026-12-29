/**
 * What the phone lends the tabs of the plugins: the history of the vaults, the vault open, which a plugin cannot switch
 * from, and the opening of a tab, which `requested` holds until the home screen draws it.
 */
import { shallowRef, watch } from 'vue'
import {
  createPluginHistory,
  type HistoryHost,
  type VaultsHost,
  type VaultSummary,
} from '@numen/plugin-host'
import { createAgentClients, type AgentClients } from '@/shared/api/clients'

/** The calls of the history the core of the phone serves. */
type PhoneHistoryClient = AgentClients['history']

function createPhoneHistory(client: PhoneHistoryClient): HistoryHost {
  return createPluginHistory({
    listChanges: client.listChanges,
    watchChanges: client.watchChanges,
    undoChangeSet: client.undoChangeSet,
    restoreChange: () => Promise.reject(new Error('the phone does not restore a change')),
  })
}

function createPhoneVaults(getVault: () => VaultSummary): VaultsHost {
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

export function createPluginTabServices(
  transport: Parameters<typeof createAgentClients>[0],
  getVault: () => VaultSummary,
) {
  const requested = shallowRef<{ readonly tab: string } | null>(null)
  return {
    requested,
    history: createPhoneHistory(createAgentClients(transport).history),
    vaults: createPhoneVaults(getVault),
    open: (tab: string): void => {
      requested.value = { tab }
    },
  }
}
