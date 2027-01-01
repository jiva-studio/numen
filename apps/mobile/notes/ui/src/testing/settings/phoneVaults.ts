/** The vaults of the phone for the stories of the settings, kept in memory. Everything is invented. */
import { asFailure, asValue, type Result } from '@numen/result'
import type { Vault, VaultApi } from '@/entities/vault'
import { PHONE_VAULT_ID, createStatusChange, createWireVault, type WireVault } from '@/shared/testing/syncWire'

export const RECIPES_ID = 'vault-recipes'

/**
 * The vaults of the phone kept in memory: Garden, the one it shows, Recipes and Journal. A vault made or got from the
 * cloud is added under its name; a vault removed from the phone leaves the list, and the open one fails with an error.
 */
export function createPhoneVaults() {
  const vaults: Vault[] = [
    { id: PHONE_VAULT_ID, name: 'Garden' },
    { id: RECIPES_ID, name: 'Recipes' },
    { id: 'vault-journal', name: 'Journal' },
  ]
  const add = (name: string): Promise<Result<string, string>> => {
    const id = `vault-${name.toLowerCase()}`
    vaults.push({ id, name })
    return Promise.resolve(asValue(id))
  }
  let openId = PHONE_VAULT_ID
  const api: VaultApi = {
    getOpenVault: () => {
      const open = vaults.find((one) => one.id === openId)
      return Promise.resolve(open ? asValue(open) : asFailure('no vault is open'))
    },
    listVaults: () => Promise.resolve(asValue([...vaults])),
    synced: {
      list: () => Promise.resolve(asValue({ away: [], syncingIds: [] })),
      getCatalog: () => undefined,
      clear: () => undefined,
    },
    openVault: (id) => {
      openId = id
      return Promise.resolve(asValue(undefined))
    },
    removeVault: (id) => {
      const index = vaults.findIndex((one) => one.id === id)
      if (id === openId) return Promise.resolve(asFailure(`${vaults[index]?.name ?? id} is the vault the window shows`))
      vaults.splice(index, 1)
      return Promise.resolve(asValue(undefined))
    },
    renameVault: (id, name) => {
      const index = vaults.findIndex((one) => one.id === id)
      vaults.splice(index, 1, { id, name })
      return Promise.resolve(asValue(undefined))
    },
    createVault: add,
    createSyncedVault: (vault) => add(vault.name),
  }
  return { api, vaults }
}

/**
 * The vaults the status stream of Numen Sync reports: Garden, synced at 09:40 unless it is not connected, and Recipes,
 * synced at 09:38, or none with `hasNoSyncedVault`. A vault connected is reported again as syncing.
 */
export function createWiredStatus(isConnected: boolean, hasNoSyncedVault = false) {
  const vaults: WireVault[] = hasNoSyncedVault ? [] : [
    createWireVault({
      name: 'Garden',
      state: isConnected ? 'connected' : 'notConnected',
      lastSyncedAt: '2026-12-21T09:40:00',
    }),
    createWireVault({ id: RECIPES_ID, name: 'Recipes', state: 'connected', lastSyncedAt: '2026-12-21T09:38:00' }),
  ]
  const status = {
    vaults,
    stream: undefined as { send: (data: unknown) => void } | undefined,
    connect: (body: unknown): object => {
      const id = String((body as { vaultId?: unknown }).vaultId ?? '')
      vaults.push(createWireVault({ id, state: 'connected', phase: 'syncing' }))
      status.stream?.send(createStatusChange({ vaults }))
      return {}
    },
  }
  return status
}
