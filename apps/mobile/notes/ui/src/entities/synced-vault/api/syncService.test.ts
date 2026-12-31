/**
 * What the phone asks of the Numen Sync plugin and what it makes of the answers.
 */
import { afterEach, describe, expect, it } from 'vitest'
import { setPluginLocales } from '@numen/plugin-host'
import { createTranslator } from '@numen/ui'
import { createSyncApi } from '@/entities/synced-vault'
import { createPluginCaller } from '@/shared/api/pluginService'
import { createPluginFetch, PluginRefusal, waitForStream } from '@/shared/testing/pluginFetch'
import {
  PHONE_VAULT_ID,
  SYNC_SERVICE,
  createRemoteVault,
  createStatusChange,
  createWireVault,
} from '@/shared/testing/syncWire'

const BASE = 'http://127.0.0.1:41234'
const SERVICE_URL = `${BASE}/${SYNC_SERVICE}`

function createApi(answers: Parameters<typeof createPluginFetch>[0] = {}) {
  const plugin = createPluginFetch(answers)
  return {
    plugin,
    api: createSyncApi(
      createPluginCaller(BASE, 't0ken', plugin.fetch),
      SYNC_SERVICE,
      () => PHONE_VAULT_ID,
    ),
  }
}

afterEach(() => {
  setPluginLocales([], createTranslator)
})

describe('createSyncApi.listRemoteVaults', () => {
  it('lists the synced vaults of the account', async () => {
    const { api, plugin } = createApi({
      ListRemoteVaults: { vaults: [createRemoteVault('Test'), createRemoteVault('Work', true)] },
    })

    expect(await api.listRemoteVaults()).toStrictEqual({
      ok: true,
      value: [
        { remoteId: 'remote-Test', name: 'Test', isConnected: false },
        { remoteId: 'remote-Work', name: 'Work', isConnected: true },
      ],
    })
    expect(plugin.requests[0]?.url).toBe(`${SERVICE_URL}/ListRemoteVaults`)
  })

  it('says why the synced vaults could not be listed', async () => {
    const { api } = createApi({
      ListRemoteVaults: new PluginRefusal('unavailable', 'the server is away', 503),
    })

    expect(await api.listRemoteVaults()).toStrictEqual({
      ok: false,
      error: 'The cloud vaults could not be listed: the server is away',
    })
  })
})

describe('createSyncApi.getConnectPreview and connectVault', () => {
  it('returns how many notes differ from the synced vault', async () => {
    const { api, plugin } = createApi({ PreviewConnect: { differCount: 2 } })

    expect(await api.getConnectPreview(PHONE_VAULT_ID, 'remote-Test')).toStrictEqual({
      ok: true,
      value: 2,
    })
    expect(plugin.requests[0]?.body).toStrictEqual({
      vaultId: PHONE_VAULT_ID,
      remoteId: 'remote-Test',
    })
  })

  it('connects the vault of the phone to a synced vault', async () => {
    const { api, plugin } = createApi({ ConnectVault: {} })

    expect(
      await api.connectVault({
        vaultId: PHONE_VAULT_ID,
        mode: 'existing',
        remoteId: 'remote-Test',
      }),
    ).toStrictEqual({ ok: true, value: undefined })
    expect(plugin.requests[0]?.url).toBe(`${SERVICE_URL}/ConnectVault`)
    expect(plugin.requests[0]?.headers.get('Authorization')).toBe('Bearer t0ken')
    expect(plugin.requests[0]?.body).toStrictEqual({
      vaultId: PHONE_VAULT_ID,
      mode: 'existing',
      remoteId: 'remote-Test',
    })
  })

  it('makes a new synced vault of the vault of the phone', async () => {
    const { api, plugin } = createApi({ ConnectVault: {} })

    expect(await api.connectVault({ vaultId: PHONE_VAULT_ID, mode: 'new' })).toStrictEqual({
      ok: true,
      value: undefined,
    })
    expect(plugin.requests[0]?.body).toStrictEqual({ vaultId: PHONE_VAULT_ID, mode: 'new' })
  })

  it('returns the sentence of the plugin for the key of a failure', async () => {
    setPluginLocales(
      [{ id: SYNC_SERVICE, locales: { en: '{"error.gone": "The folder of {name} is gone"}' } }],
      createTranslator,
    )
    const { api } = createApi({
      ConnectVault: new PluginRefusal('failed_precondition', 'error.gone', 412, { name: 'Work' }),
    })

    expect(await api.connectVault({ vaultId: PHONE_VAULT_ID, mode: 'new' })).toStrictEqual({
      ok: false,
      error: 'The folder of Work is gone',
    })
  })

  it('returns the reason alone when the vault was not connected', async () => {
    const { api } = createApi({
      ConnectVault: new PluginRefusal('unavailable', 'the server is away', 503),
    })

    expect(await api.connectVault({ vaultId: PHONE_VAULT_ID, mode: 'new' })).toStrictEqual({
      ok: false,
      error: 'the server is away',
    })
  })
})

describe('createSyncApi.watchStatus', () => {
  it('reads each status of the stream with the vault of the phone', async () => {
    const { api, plugin } = createApi()
    const abort = new AbortController()
    const watching = api.watchStatus(abort.signal)

    const first = watching.next()
    const stream = await waitForStream(plugin)
    stream.send(
      createStatusChange({
        vaults: [
          createWireVault({
            state: 'connected',
            phase: 'paused',
            pausedDeletions: { id: 'pause-1' },
            lastSyncedAt: '2026-12-21T09:40:00Z',
          }),
        ],
      }),
    )

    const answer = await first
    expect(answer.done).toBe(false)
    const status = answer.done === true ? undefined : answer.value
    expect(status?.hasIdentity).toBe(true)
    expect(status?.isSyncChosen).toBe(true)
    expect(status?.vault).toStrictEqual({
      id: PHONE_VAULT_ID,
      state: 'connected',
      phase: 'paused',
      lastSyncedAt: '2026-12-21T09:40:00Z',
      failure: '',
    })
    abort.abort()
    expect((await watching.next()).done).toBe(true)
  })

  it('follows the status over one stream for every caller', async () => {
    const { api, plugin } = createApi()
    const first = api.watchStatus(new AbortController().signal).next()
    ;(await waitForStream(plugin)).send(
      createStatusChange({ vaults: [createWireVault({ state: 'connected' })] }),
    )
    await first

    const later = await api.watchStatus(new AbortController().signal).next()

    expect(later.done === true ? 'ended' : later.value.vault?.state).toBe('connected')
    expect(plugin.streams).toHaveLength(1)
  })

  it('reads the status of the vault the phone shows among the vaults of the phone', async () => {
    const { api, plugin } = createApi()
    const watching = api.watchStatus(new AbortController().signal)

    const first = watching.next()
    ;(await waitForStream(plugin)).send(
      createStatusChange({
        vaults: [
          createWireVault({ id: 'vault-garden', state: 'notConnected' }),
          createWireVault({ state: 'connected' }),
        ],
      }),
    )

    const answer = await first
    const vault = answer.done === true ? undefined : answer.value.vault
    expect(vault?.id).toBe(PHONE_VAULT_ID)
    expect(vault?.state).toBe('connected')
  })

  it('reads a status with no vault as no vault of the phone', async () => {
    const { api, plugin } = createApi()
    const watching = api.watchStatus(new AbortController().signal)

    const first = watching.next()
    ;(await waitForStream(plugin)).send(createStatusChange({ vaults: [] }))

    const answer = await first
    expect(answer.done === true ? 'ended' : answer.value.vault).toBeUndefined()
  })

  it('ends with the reason when Numen Sync does not run on the phone', async () => {
    const { api } = createApi({
      WatchStatus: new PluginRefusal('requirement_unmet', 'Numen Sync needs an identity', 412),
    })

    const answer = await api.watchStatus(new AbortController().signal).next()

    expect(answer.done).toBe(true)
    expect(answer.value).toBeTypeOf('string')
  })
})

describe('createSyncApi reading the answers of another version of the plugin', () => {
  it('reads a synced vault with missing or mistyped fields as empty', async () => {
    const { api } = createApi({
      ListRemoteVaults: { vaults: [null, 'Work', { remoteId: 7, name: false, isConnected: 'yes' }] },
    })

    const empty = { remoteId: '', name: '', isConnected: false }
    expect(await api.listRemoteVaults()).toStrictEqual({ ok: true, value: [empty, empty, empty] })
  })

  it('reads a list of synced vaults that is not a list as no synced vault', async () => {
    const { api } = createApi({ ListRemoteVaults: { vaults: 'Work' } })

    expect(await api.listRemoteVaults()).toStrictEqual({ ok: true, value: [] })
  })

  it('reads a state and a phase of the vault it does not know as not connected and not synced', async () => {
    const { api, plugin } = createApi()
    const watching = api.watchStatus(new AbortController().signal)

    const first = watching.next()
    ;(await waitForStream(plugin)).send({
      ...createStatusChange(),
      vaults: [{ ...createWireVault(), state: 'archived', phase: 'archiving' }],
    })

    const answer = await first
    expect(answer.done === true ? 'ended' : answer.value.vault).toMatchObject({
      state: 'notConnected',
      phase: 'none',
    })
  })

  it('reads a count of differing notes that is not a number as none', async () => {
    const { api } = createApi({ PreviewConnect: { differCount: '2' } })

    expect(await api.getConnectPreview(PHONE_VAULT_ID, 'remote-Test')).toStrictEqual({ ok: true, value: 0 })
  })

  it('reads a status with no identity and no sync chosen, and a vault with no phase', async () => {
    const { api, plugin } = createApi()
    const watching = api.watchStatus(new AbortController().signal)

    const first = watching.next()
    const vault: Record<string, unknown> = { ...createWireVault({ state: 'connected' }) }
    delete vault.phase
    ;(await waitForStream(plugin)).send({
      ...createStatusChange({ hasIdentity: false, isSyncChosen: false }),
      vaults: [vault],
    })

    const answer = await first
    const status = answer.done === true ? undefined : answer.value
    expect(status).toStrictEqual({
      hasIdentity: false,
      isSyncChosen: false,
      stopReason: '',
      vaults: [
        { id: PHONE_VAULT_ID, state: 'connected', phase: 'none', lastSyncedAt: '', failure: '' },
      ],
      vault: {
        id: PHONE_VAULT_ID,
        state: 'connected',
        phase: 'none',
        lastSyncedAt: '',
        failure: '',
      },
    })
  })
})
