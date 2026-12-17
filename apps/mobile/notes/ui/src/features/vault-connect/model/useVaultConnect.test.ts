/**
 * How the phone connects its vault to a synced vault of the account, or makes a new synced vault of it, and asks
 * first when notes differ. The words and answers of that question are in useConnectQuestion.test.ts.
 */
import { describe, expect, it } from 'vitest'
import { createSyncApi } from '@/entities/synced-vault'
import { createPluginCaller } from '@/shared/api/pluginService'
import { createPluginFetch, PluginRefusal } from '@/shared/testing/pluginFetch'
import { PHONE_VAULT_ID, SYNC_SERVICE, createRemoteVault } from '@/shared/testing/syncWire'
import { useVaultConnect } from './useVaultConnect'

function createConnect(
  answers: Parameters<typeof createPluginFetch>[0],
  getVaultId: () => string | undefined = () => PHONE_VAULT_ID,
) {
  const plugin = createPluginFetch({ ConnectVault: {}, ...answers })
  const api = createSyncApi(createPluginCaller('http://127.0.0.1:1', 't0ken', plugin.fetch), SYNC_SERVICE, () => PHONE_VAULT_ID)
  return { plugin, connect: useVaultConnect(api, getVaultId) }
}

describe('useVaultConnect', () => {
  it('lists the synced vaults of the account', async () => {
    const { connect } = createConnect({ ListRemoteVaults: { vaults: [createRemoteVault('Test')] } })

    await connect.load()

    expect(connect.remote.value).toStrictEqual([{ remoteId: 'remote-Test', name: 'Test', isConnected: false }])
    expect(connect.problem.value).toBe('')
  })

  it('says why the synced vaults could not be listed', async () => {
    const { connect } = createConnect({
      ListRemoteVaults: new PluginRefusal('unavailable', 'the server is away', 503),
    })

    await connect.load()

    expect(connect.problem.value).toBe('The cloud vaults could not be listed: the server is away')
  })

  it('connects at once when no note differs from the synced vault', async () => {
    const { connect, plugin } = createConnect({ PreviewConnect: { differCount: 0 } })

    await connect.connectExisting('remote-Test')

    expect(plugin.getRequests('PreviewConnect').map((request) => request.body)).toStrictEqual([
      { vaultId: PHONE_VAULT_ID, remoteId: 'remote-Test' },
    ])
    expect(plugin.getRequests('ConnectVault').map((request) => request.body)).toStrictEqual([
      { vaultId: PHONE_VAULT_ID, mode: 'existing', remoteId: 'remote-Test' },
    ])
    expect(connect.confirmation.question.value).toBe('')
  })

  it('asks before it connects a vault with a note of another text', async () => {
    const { connect, plugin } = createConnect({ PreviewConnect: { differCount: 1 } })

    await connect.connectExisting('remote-Test')

    expect(connect.confirmation.question.value).toBe('1 note differs from the vault in the cloud. Get it anyway?')
    expect(plugin.getRequests('ConnectVault')).toHaveLength(0)

    await connect.confirmation.confirm()

    expect(plugin.getRequests('ConnectVault').map((request) => request.body)).toStrictEqual([
      { vaultId: PHONE_VAULT_ID, mode: 'existing', remoteId: 'remote-Test' },
    ])
    expect(connect.confirmation.question.value).toBe('')
    expect(connect.isBusy.value).toBe(false)
  })

  it('connects nothing when the person cancels the question', async () => {
    const { connect, plugin } = createConnect({ PreviewConnect: { differCount: 1 } })

    await connect.connectExisting('remote-Test')
    connect.confirmation.cancel()

    expect(connect.confirmation.question.value).toBe('')
    expect(plugin.getRequests('ConnectVault')).toHaveLength(0)
  })

  it('says why the confirmed connection failed', async () => {
    const { connect } = createConnect({
      PreviewConnect: { differCount: 1 },
      ConnectVault: new PluginRefusal('failed_precondition', 'the vault is synced already', 400),
    })

    await connect.connectExisting('remote-Test')
    await connect.confirmation.confirm()

    expect(connect.problem.value).toContain('the vault is synced already')
    expect(connect.isBusy.value).toBe(false)
  })

  it('makes a new synced vault of the vault of the phone', async () => {
    const { connect, plugin } = createConnect({})

    await connect.connectNew()

    expect(plugin.getRequests('ConnectVault').map((request) => request.body)).toStrictEqual([
      { vaultId: PHONE_VAULT_ID, mode: 'new' },
    ])
  })

  it('connects one vault at a time', async () => {
    const { connect, plugin } = createConnect({ PreviewConnect: { differCount: 0 } })

    await Promise.all([connect.connectExisting('remote-Test'), connect.connectExisting('remote-Test')])

    expect(plugin.getRequests('PreviewConnect')).toHaveLength(1)
    expect(plugin.getRequests('ConnectVault')).toHaveLength(1)
  })

  it('connects nothing while the vault of the phone is not known', async () => {
    const { connect, plugin } = createConnect({ PreviewConnect: { differCount: 0 } }, () => undefined)

    await connect.connectExisting('remote-Test')
    await connect.connectNew()

    expect(plugin.requests).toHaveLength(0)
  })

  it('says why the connection failed', async () => {
    const { connect } = createConnect({
      PreviewConnect: { differCount: 0 },
      ConnectVault: new PluginRefusal('failed_precondition', 'the vault is synced already', 400),
    })

    await connect.connectExisting('remote-Test')

    expect(connect.problem.value).toContain('the vault is synced already')
    expect(connect.isBusy.value).toBe(false)
  })
})
