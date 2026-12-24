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

function createGate() {
  let blockedMethod: string | undefined
  let release: () => void = () => undefined
  let opened = Promise.resolve()
  let blockedCount = 0
  return {
    close(method: string): void {
      blockedMethod = method
      opened = new Promise((resolve) => {
        release = resolve
      })
    },
    open(): void {
      blockedMethod = undefined
      release()
    },
    async waitForBlocked(): Promise<void> {
      for (let attempt = 0; attempt < 50 && blockedCount === 0; attempt++) {
        await new Promise((resolve) => setTimeout(resolve, 0))
      }
    },
    wrap(fetcher: typeof fetch): typeof fetch {
      return async (input, init) => {
        if (blockedMethod !== undefined && String(input).endsWith(`/${blockedMethod}`)) {
          blockedCount += 1
          await opened
        }
        return fetcher(input, init)
      }
    },
  }
}

function createConnect(
  answers: Parameters<typeof createPluginFetch>[0],
  getVaultId: () => string | undefined = () => PHONE_VAULT_ID,
  gate?: ReturnType<typeof createGate>,
) {
  const plugin = createPluginFetch({ ConnectVault: {}, ...answers })
  const fetcher = gate === undefined ? plugin.fetch : gate.wrap(plugin.fetch)
  const api = createSyncApi(createPluginCaller('http://127.0.0.1:1', 't0ken', fetcher), SYNC_SERVICE, () => PHONE_VAULT_ID)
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
    expect(connect.remote.value).toStrictEqual([])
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

  it('lists no synced vault and says no problem before it lists them', () => {
    const { connect } = createConnect({})

    expect(connect.remote.value).toStrictEqual([])
    expect(connect.problem.value).toBe('')
    expect(connect.isBusy.value).toBe(false)
  })

  it('says why the vault could not be connected', async () => {
    const { connect } = createConnect({
      ConnectVault: new PluginRefusal('unavailable', 'the server is away', 503),
    })

    await connect.connectNew()

    expect(connect.problem.value).toBe('The vault could not be connected: the server is away')
  })

  it('says why it could not tell which notes differ, and connects nothing', async () => {
    const { connect, plugin } = createConnect({
      PreviewConnect: new PluginRefusal('unavailable', 'the server is away', 503),
    })

    await connect.connectExisting('remote-Test')

    expect(connect.problem.value).toBe('The vault could not be connected: the server is away')
    expect(plugin.getRequests('ConnectVault')).toHaveLength(0)
  })

  it('forgets the problem of the last listing once a new synced vault is made', async () => {
    const { connect } = createConnect({ ListRemoteVaults: new PluginRefusal('unavailable', 'the server is away', 503) })
    await connect.load()

    await connect.connectNew()

    expect(connect.problem.value).toBe('')
  })

  it('forgets the problem of the last listing once the person gets the vault anyway', async () => {
    const { connect, plugin } = createConnect({
      PreviewConnect: { differCount: 1 },
      ListRemoteVaults: new PluginRefusal('unavailable', 'the server is away', 503),
    })
    await connect.connectExisting('remote-Test')
    await connect.load()

    await connect.confirmation.confirm()

    expect(plugin.getRequests('ConnectVault')).toHaveLength(1)
    expect(connect.problem.value).toBe('')
  })

  it('drops the question when the person connects a vault whose notes do not differ', async () => {
    const { connect, plugin } = createConnect({
      PreviewConnect: (body: unknown) => ({ differCount: (body as { remoteId: string }).remoteId === 'remote-Test' ? 1 : 0 }),
    })
    await connect.connectExisting('remote-Test')

    await connect.connectExisting('remote-Work')

    expect(connect.confirmation.question.value).toBe('')
    await connect.confirmation.confirm()
    expect(plugin.getRequests('ConnectVault').map((request) => request.body)).toStrictEqual([
      { vaultId: PHONE_VAULT_ID, mode: 'existing', remoteId: 'remote-Work' },
    ])
  })

  it('drops the question when the person makes a new synced vault', async () => {
    const { connect, plugin } = createConnect({ PreviewConnect: { differCount: 1 } })
    await connect.connectExisting('remote-Test')

    await connect.connectNew()

    expect(connect.confirmation.question.value).toBe('')
    await connect.confirmation.confirm()
    expect(plugin.getRequests('ConnectVault').map((request) => request.body)).toStrictEqual([
      { vaultId: PHONE_VAULT_ID, mode: 'new' },
    ])
  })

  it('is busy while the vault the person got anyway connects, and connects nothing else meanwhile', async () => {
    const gate = createGate()
    const { connect, plugin } = createConnect({ PreviewConnect: { differCount: 1 } }, undefined, gate)
    await connect.connectExisting('remote-Test')

    gate.close('ConnectVault')
    const confirming = connect.confirmation.confirm()
    await gate.waitForBlocked()
    expect(connect.isBusy.value).toBe(true)
    await connect.connectNew()
    gate.open()
    await confirming

    expect(plugin.getRequests('ConnectVault').map((request) => request.body)).toStrictEqual([
      { vaultId: PHONE_VAULT_ID, mode: 'existing', remoteId: 'remote-Test' },
    ])
    expect(connect.isBusy.value).toBe(false)
  })

  it('connects nothing when the person gets a vault anyway while another vault is being checked', async () => {
    const gate = createGate()
    const { connect, plugin } = createConnect({ PreviewConnect: { differCount: 1 } }, undefined, gate)
    await connect.connectExisting('remote-Test')

    gate.close('PreviewConnect')
    const checking = connect.connectExisting('remote-Work')
    await gate.waitForBlocked()
    await connect.confirmation.confirm()
    gate.open()
    await checking

    expect(plugin.getRequests('ConnectVault')).toHaveLength(0)
  })
})
