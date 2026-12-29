/**
 * The switch of the sync of a vault over the real calls to Numen Sync, whose plugin keeps the state of the vault and
 * the synced vaults of the cloud as its backend does.
 */
import { describe, expect, it } from 'vitest'
import { createSyncApi, createVaultSync } from '@/entities/synced-vault'
import { createPluginCaller } from '@/shared/api/pluginService'
import { createMemoryStorage } from '@/shared/testing/memoryStorage'
import { createPluginFetch, PluginRefusal } from '@/shared/testing/pluginFetch'
import {
  PHONE_VAULT_ID,
  SYNC_SERVICE,
  createRemoteVault,
  createWireVault,
  type WireVault,
} from '@/shared/testing/syncWire'

const NO_NETWORK = new PluginRefusal('unavailable', 'no network', 503)
const GARDEN = createRemoteVault('Garden')

type Answers = NonNullable<Parameters<typeof createPluginFetch>[0]>

function startSync(state: WireVault['state'], answers: Answers = {}) {
  let vault = createWireVault({
    state,
    remoteId: state === 'connected' ? GARDEN.remoteId : '',
  })
  const plugin = createPluginFetch({
    ListVaults: () => ({ vaults: [createWireVault({ id: 'vault-other' }), vault] }),
    ListRemoteVaults: () => ({
      vaults: [{ ...GARDEN, isConnected: vault.remoteId === GARDEN.remoteId }],
    }),
    ConnectVault: (body: unknown) => {
      const { remoteId = 'remote-new' } = body as { remoteId?: string }
      vault = createWireVault({ state: 'connected', remoteId })
      return {}
    },
    StopSyncingVault: () => {
      vault = createWireVault()
      return {}
    },
    ...answers,
  })
  const api = createSyncApi(
    createPluginCaller('http://127.0.0.1:41234', 't0ken', plugin.fetch),
    SYNC_SERVICE,
    () => PHONE_VAULT_ID,
  )
  const getBodies = (method: string) => plugin.getRequests(method).map(({ body }) => body)
  return { sync: createVaultSync(api, createMemoryStorage()), getBodies }
}

const CONNECTED_AS_NEW = [{ vaultId: PHONE_VAULT_ID, mode: 'new' }]

describe('createVaultSync', () => {
  it('connects the vault to the synced vault it had before when its sync is turned on again', async () => {
    const { sync, getBodies } = startSync('connected')

    expect(await sync.disable(PHONE_VAULT_ID)).toMatchObject({ ok: true })
    expect(await sync.enable(PHONE_VAULT_ID)).toMatchObject({ ok: true })

    expect(getBodies('StopSyncingVault')).toStrictEqual([
      { vaultId: PHONE_VAULT_ID, deleteCloudCopy: false },
    ])
    expect(getBodies('ConnectVault')).toStrictEqual([
      { vaultId: PHONE_VAULT_ID, mode: 'existing', remoteId: GARDEN.remoteId },
    ])
  })

  it('connects a vault that never synced to a new synced vault', async () => {
    const { sync, getBodies } = startSync('notConnected')

    await sync.enable(PHONE_VAULT_ID)

    expect(getBodies('ConnectVault')).toStrictEqual(CONNECTED_AS_NEW)
  })

  it.each([
    ['the cloud deleted the one it had', []],
    ['another vault is connected to the one it had', [{ ...GARDEN, isConnected: true }]],
  ])('connects the vault to a new synced vault when %s', async (_reason, vaults) => {
    const { sync, getBodies } = startSync('connected', { ListRemoteVaults: { vaults } })

    await sync.disable(PHONE_VAULT_ID)
    await sync.enable(PHONE_VAULT_ID)

    expect(getBodies('ConnectVault')).toStrictEqual(CONNECTED_AS_NEW)
  })

  it('connects nothing while the synced vaults cannot be listed', async () => {
    const { sync, getBodies } = startSync('connected', { ListRemoteVaults: NO_NETWORK })
    await sync.disable(PHONE_VAULT_ID)

    expect(await sync.enable(PHONE_VAULT_ID)).toMatchObject({ ok: false })

    expect(getBodies('ConnectVault')).toStrictEqual([])
  })

  it('gives the synced vault the vault had as its copy once the sync is off', async () => {
    const { sync } = startSync('connected')
    expect(await sync.getState(PHONE_VAULT_ID)).toStrictEqual({
      ok: true,
      value: { kind: 'on', copyId: '' },
    })

    await sync.disable(PHONE_VAULT_ID)

    expect(await sync.getState(PHONE_VAULT_ID)).toStrictEqual({
      ok: true,
      value: { kind: 'off', copyId: GARDEN.remoteId },
    })
  })

  it('remembers no copy when the sync could not be turned off', async () => {
    const { sync } = startSync('notConnected', { StopSyncingVault: NO_NETWORK })

    expect(await sync.disable(PHONE_VAULT_ID)).toStrictEqual({ ok: false, error: 'no network' })

    expect(await sync.getState(PHONE_VAULT_ID)).toMatchObject({ value: { copyId: '' } })
  })

  it('gives the state of a vault another person shares and of one Numen Sync does not list', async () => {
    const { sync } = startSync('received')

    expect(await sync.getState(PHONE_VAULT_ID)).toMatchObject({ value: { kind: 'received' } })
    expect(await sync.getState('vault-unknown')).toMatchObject({ value: { kind: 'off' } })
  })

  it('returns why the state could not be read', async () => {
    const { sync, getBodies } = startSync('connected', { ListVaults: NO_NETWORK })
    const failure = { ok: false, error: 'no network' }

    expect(await sync.getState(PHONE_VAULT_ID)).toStrictEqual(failure)
    expect(await sync.disable(PHONE_VAULT_ID)).toStrictEqual(failure)
    expect(getBodies('StopSyncingVault')).toStrictEqual([])
  })
})
