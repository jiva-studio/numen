/**
 * The vaults service as the settings view calls it: the fixtures of testdata/api are the JSON the Go
 * messages encode to, read here as the TypeScript messages, and a failed call throws the message of the
 * backend.
 */
import { describe, expect, it } from 'vitest'
import { createApi } from '@numen/plugin-sdk'
import { SERVICE } from '../../api/call'
import { createStatusClient, createVaultsClient, WITHOUT_START } from './vaults'
type VaultsClient = ReturnType<typeof createVaultsClient>

type ListVaultsResponse = Awaited<ReturnType<VaultsClient['listVaults']>>
type ListRemoteVaultsResponse = Awaited<ReturnType<VaultsClient['listRemoteVaults']>>
type ConnectVaultRequest = Parameters<VaultsClient['connectVault']>[0]
type GetStatusResponse = Awaited<ReturnType<VaultsClient['getStatus']>>
type PreviewConnectRequest = Parameters<VaultsClient['getConnectPreview']>[0]
type PreviewConnectResponse = Awaited<ReturnType<VaultsClient['getConnectPreview']>>

const fixtures = import.meta.glob('../../../testdata/api/*.json', {
  eager: true,
  import: 'default',
}) as Record<string, unknown>

const read = (name: string): unknown => fixtures[`../../../testdata/api/${name}.json`]

const ORIGIN = 'http://window'

interface Sent {
  readonly url: string
  readonly body: unknown
}

const createClient = (respond: () => Response) => {
  const sent: Sent[] = []
  const client = createVaultsClient(
    createApi(SERVICE, {
      origin: ORIGIN,
      fetch: async (url, init) => {
        sent.push({ url: String(url), body: JSON.parse(String(init?.body)) })
        return respond()
      },
    }),
  )
  return { client, sent }
}

describe('the client of the vaults service', () => {
  it('answers a device with no identity when the host does not start the backend', async () => {
    const { client } = createClient(() =>
      Response.json({ code: 'requirement_unmet', message: 'needs identity' }, { status: 503 }),
    )

    expect((await client.getStatus()).hasIdentity).toBe(false)
  })

  it('stops the sync of a vault by its id', async () => {
    const { client, sent } = createClient(() => Response.json({}))

    await client.stopSyncingVault({ vaultId: 'v1', deleteCloudCopy: true })

    expect(sent.map((one) => [one.url.split('/').at(-1), one.body])).toStrictEqual([
      ['StopSyncingVault', { vaultId: 'v1', deleteCloudCopy: true }],
    ])
  })

  it('deletes the cloud copy of a vault by its synced id', async () => {
    const { client, sent } = createClient(() => Response.json({}))

    await client.deleteCloudVault({ remoteId: 'aa11' })

    expect(sent.map((one) => [one.url.split('/').at(-1), one.body])).toStrictEqual([
      ['DeleteCloudVault', { remoteId: 'aa11' }],
    ])
  })

  it('resolves paused deletions for a vault', async () => {
    const { client, sent } = createClient(() => Response.json({}))

    await client.resolveDeletions({ vaultId: 'v1', pauseId: 'p1', choice: 'keep' })

    expect(sent.map((one) => [one.url.split('/').at(-1), one.body])).toStrictEqual([
      ['ResolveDeletions', { vaultId: 'v1', pauseId: 'p1', choice: 'keep' }],
    ])
  })

  it('throws other failures from getStatus and requirement_unmet from listVaults', async () => {
    const unavailable = createClient(() =>
      Response.json({ code: 'unavailable', message: 'down' }, { status: 503 }),
    )
    const unmet = createClient(() =>
      Response.json({ code: 'requirement_unmet', message: 'needs identity' }, { status: 503 }),
    )

    await expect(unavailable.client.getStatus()).rejects.toThrow('Numen is busy; try again')
    await expect(unmet.client.listVaults()).rejects.toThrow('service unavailable')
  })
})

describe('the reads of the vaults service before Numen Sync is chosen', () => {
  const createIdleClient = () => {
    const starts: (string | null)[] = []
    const api = createApi(SERVICE, {
      origin: ORIGIN,
      fetch: async (_url, init) => {
        starts.push(new Headers(init?.headers).get('Numen-Start-Plugin'))
        return Response.json({ code: 'not_started', message: 'not running' }, { status: 503 })
      },
    })
    return { client: createVaultsClient(api), status: createStatusClient(api), starts }
  }

  it('reads the status for a view without starting the backend and answers that Numen Sync is not chosen', async () => {
    const { client, starts } = createIdleClient()

    const status = await client.getStatus(WITHOUT_START)

    expect(status).toStrictEqual({
      hasIdentity: true,
      isSyncChosen: false,
      isReachable: false,
      stopReason: '',
      subscriptionChanges: 0,
      catalogChanges: 0,
    })
    expect(starts).toStrictEqual(['never'])
  })

  it('lists no vault for a view without starting the backend', async () => {
    const { client, starts } = createIdleClient()

    expect((await client.listVaults(WITHOUT_START)).vaults).toStrictEqual([])
    expect(starts).toStrictEqual(['never'])
  })

  it('watches the status without starting the backend and ends with the failure that says why', async () => {
    const { status, starts } = createIdleClient()
    const stream = status.watchStatus(new AbortController().signal)

    const first = await stream.next()

    expect(first).toStrictEqual({
      done: true,
      value: { code: 'not_started', message: 'not running' },
    })
    expect(starts).toStrictEqual(['never'])
  })

  it('starts the backend for the vault list of an action', async () => {
    const { client, starts } = createIdleClient()

    await expect(client.listVaults()).rejects.toThrow('service unavailable')
    expect(starts).toStrictEqual([null])
  })

  it('starts the backend for the status of an action', async () => {
    const { client, starts } = createIdleClient()

    await client.getStatus()

    expect(starts).toStrictEqual([null])
  })
})

describe('the fixtures of the vaults service', () => {
  it('reads the ListVaults fixture as ListVaultsResponse', () => {
    const response = read('ListVaults.response') as ListVaultsResponse

    expect(read('ListVaults.request')).toStrictEqual({})
    expect(response.vaults.map((one) => one.state)).toStrictEqual([
      'connected',
      'notConnected',
      'received',
    ])
    expect(response.vaults.at(0)).toStrictEqual({
      id: '01JCX6Q4ZB3W8N2V7T5R9K1M0P',
      name: 'Test',
      path: '/home/person/Test',
      state: 'connected',
      phase: 'paused',
      lastSyncedAt: '2026-11-23T12:00:00Z',
      conflictCount: 1,
      pausedDeletions: {
        id: '4f1c2a9e7b3d5608c1e2f3a4b5c6d7e8',
        count: 5,
        tracked: 10,
        direction: 'send',
      },
      remoteId: '00112233445566778899aabbccddeeff',
      syncedBytes: 1_932_735_283,
      totalBytes: 2_040_109_465,
      pendingFiles: 49,
      onDemandFiles: 12,
      onDemandBytes: 524_288_000,
      problem: '',
    })
  })

  it('reads the ListRemoteVaults fixture as ListRemoteVaultsResponse', () => {
    const response = read('ListRemoteVaults.response') as ListRemoteVaultsResponse

    expect(read('ListRemoteVaults.request')).toStrictEqual({})
    expect(response.vaults.map((one) => one.name)).toStrictEqual(['Test', 'Work'])
    expect(response.vaults.map((one) => one.isConnected)).toStrictEqual([true, false])
    expect(response.vaults.map((one) => one.sizeBytes)).toStrictEqual([3_145_728, 0])
  })

  it('reads the ConnectVault fixture as ConnectVaultRequest', () => {
    const request: ConnectVaultRequest = {
      vaultId: '01JCX6Q4ZB3W8N2V7T5R9K1M0Q',
      mode: 'existing',
      remoteId: '00112233445566778899aabbccddeeff',
    }

    expect(read('ConnectVault.request')).toStrictEqual(request)
    expect(read('ConnectVault.response')).toStrictEqual({})
  })

  it('reads the PreviewConnect fixture as PreviewConnectRequest and PreviewConnectResponse', () => {
    const request: PreviewConnectRequest = {
      vaultId: '01JCX6Q4ZB3W8N2V7T5R9K1M0Q',
      remoteId: '00112233445566778899aabbccddeeff',
    }
    const response: PreviewConnectResponse = { differCount: 2 }

    expect(read('PreviewConnect.request')).toStrictEqual(request)
    expect(read('PreviewConnect.response')).toStrictEqual(response)
  })

  it('reads the ResolveDeletions fixture as ResolveDeletionsRequest', () => {
    expect(read('ResolveDeletions.request')).toStrictEqual({
      vaultId: '01JCX6Q4ZB3W8N2V7T5R9K1M0P',
      pauseId: '4f1c2a9e7b3d5608c1e2f3a4b5c6d7e8',
      choice: 'keep',
    })
    expect(read('ResolveDeletions.response')).toStrictEqual({})
  })

  it('reads the GetStatus fixture as GetStatusResponse', () => {
    const response: GetStatusResponse = {
      hasIdentity: true,
      isSyncChosen: true,
      isReachable: true,
      stopReason: 'health.vaultSyncPaused',
      params: { vault: 'Recipes', count: '6', total: '10' },
      subscriptionChanges: 2,
      catalogChanges: 1,
    }

    expect(read('GetStatus.request')).toStrictEqual({})
    expect(read('GetStatus.response')).toStrictEqual(response)
  })
})

describe('the vaults client', () => {
  it('asks ListVaults and answers its response', async () => {
    const answer = read('ListVaults.response') as ListVaultsResponse
    const { client, sent } = createClient(() => Response.json(answer))

    const response = await client.listVaults()

    expect(sent).toStrictEqual([{ url: `${ORIGIN}/${SERVICE}/ListVaults`, body: {} }])
    expect(response).toStrictEqual(answer)
  })

  it('asks ListRemoteVaults and answers its response', async () => {
    const answer = read('ListRemoteVaults.response') as ListRemoteVaultsResponse
    const { client, sent } = createClient(() => Response.json(answer))

    const response = await client.listRemoteVaults()

    expect(sent).toStrictEqual([{ url: `${ORIGIN}/${SERVICE}/ListRemoteVaults`, body: {} }])
    expect(response).toStrictEqual(answer)
  })

  it('sends the vault, the mode and the remote vault of ConnectVault', async () => {
    const request = read('ConnectVault.request') as ConnectVaultRequest
    const { client, sent } = createClient(() => Response.json({}))

    await client.connectVault(request)

    expect(sent).toStrictEqual([{ url: `${ORIGIN}/${SERVICE}/ConnectVault`, body: request }])
  })

  it('asks PreviewConnect and answers its response', async () => {
    const request = read('PreviewConnect.request') as PreviewConnectRequest
    const answer = read('PreviewConnect.response') as PreviewConnectResponse
    const { client, sent } = createClient(() => Response.json(answer))

    const response = await client.getConnectPreview(request)

    expect(sent).toStrictEqual([{ url: `${ORIGIN}/${SERVICE}/PreviewConnect`, body: request }])
    expect(response).toStrictEqual(answer)
  })

  it('asks GetStatus and answers its response', async () => {
    const answer = read('GetStatus.response') as GetStatusResponse
    const { client, sent } = createClient(() => Response.json(answer))

    const response = await client.getStatus()

    expect(sent).toStrictEqual([{ url: `${ORIGIN}/${SERVICE}/GetStatus`, body: {} }])
    expect(response).toStrictEqual(answer)
  })

  it('throws the sentence of the key a failed call answers', async () => {
    const { client } = createClient(() =>
      Response.json(
        {
          code: 'failed_precondition',
          message: 'error.folderMissing',
          params: { name: 'Recipes', path: '/notes/Recipes' },
        },
        { status: 412 },
      ),
    )

    const answer = client.connectVault({ vaultId: 'Recipes', mode: 'new' })

    await expect(answer).rejects.toThrow('The folder of the vault «Recipes» is missing')
  })

  it('throws the text of the code of a failed call', async () => {
    const { client } = createClient(() =>
      Response.json(
        { code: 'failed_precondition', message: 'a copy of a connected vault' },
        { status: 412 },
      ),
    )

    const answer = client.connectVault({ vaultId: 'Copy', mode: 'new' })

    await expect(answer).rejects.toThrow('not possible right now')
  })
})
