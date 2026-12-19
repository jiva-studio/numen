/**
 * The account methods of the service as the settings view calls them: the fixtures of testdata/api are the JSON the
 * Go messages encode to, and a failed call throws an error with the code of the backend.
 */
import { describe, expect, it } from 'vitest'
import { createApi } from '@numen/plugin-sdk'
import { SERVICE } from '../../api/call'
import { getFailureCode } from '../../api/failure'
import { createAccountClient, type AccountClient } from './account'

const fixtures = import.meta.glob('../../../testdata/api/*.json', {
  eager: true,
  import: 'default',
}) as Record<string, unknown>

const read = (name: string): unknown => fixtures[`../../../testdata/api/${name}.json`]

const createClient = (respond: () => Response) => {
  const sent: { url: string; body: unknown }[] = []
  const client = createAccountClient(
    createApi(SERVICE, {
      origin: 'http://window',
      fetch: async (url, init) => {
        sent.push({ url: String(url), body: JSON.parse(String(init?.body)) })
        return respond()
      },
    }),
  )
  return { client, sent }
}

const answer = (body: unknown): Response => Response.json(body)

describe('the fixtures of the identity methods', () => {
  it('reads the GetAccountState fixture as an account state', () => {
    const response: Awaited<ReturnType<AccountClient['getAccountState']>> = {
      hasIdentity: true,
      account: '0123456789abcdef0123456789abcdef',
      isDeleted: true,
    }

    expect(read('GetAccountState.request')).toStrictEqual({})
    expect(read('GetAccountState.response')).toStrictEqual(response)
  })

  it('reads the fixtures of the deletion and the export', () => {
    expect(read('DeleteCloudData.response')).toStrictEqual({})
    expect(read('ExportAccountData.response')).toStrictEqual({
      document: '{"account":"0123456789abcdef0123456789abcdef","vaults":[]}',
    })
  })
})

describe('createAccountClient', () => {
  it('answers a device with no identity when the host does not start the backend', async () => {
    const { client, sent } = createClient(() =>
      Response.json({ code: 'requirement_unmet', message: 'needs identity' }, { status: 503 }),
    )

    expect((await client.getAccountState()).hasIdentity).toBe(false)
    expect(sent).toStrictEqual([{ url: `http://window/${SERVICE}/GetAccountState`, body: {} }])
  })

  it('throws the failure of a backend that did not start', async () => {
    const { client } = createClient(() =>
      Response.json({ code: 'not_started', message: 'not running' }, { status: 503 }),
    )

    const failure: unknown = await client.getAccountState().catch((error: unknown) => error)

    expect(getFailureCode(failure)).toBe('not_started')
  })

  it('returns the account state from GetAccountState', async () => {
    const body = read('GetAccountState.response')
    const { client, sent } = createClient(() => answer(body))

    expect(await client.getAccountState()).toStrictEqual(body)
    expect(sent).toStrictEqual([{ url: `http://window/${SERVICE}/GetAccountState`, body: {} }])
  })

  it('throws other failures from getAccountState instead of falling back', async () => {
    const { client } = createClient(() =>
      Response.json({ code: 'unavailable', message: 'down' }, { status: 503 }),
    )

    await expect(client.getAccountState()).rejects.toMatchObject({ code: 'unavailable' })
  })

  it('throws requirement_unmet on calls without an identity fallback', async () => {
    const { client } = createClient(() =>
      Response.json({ code: 'requirement_unmet', message: 'needs identity' }, { status: 503 }),
    )

    await expect(client.deleteCloudData()).rejects.toMatchObject({ code: 'requirement_unmet' })
  })

  it('sends the method of the service to delete the cloud data', async () => {
    const { client, sent } = createClient(() => answer(read('DeleteCloudData.response')))

    await client.deleteCloudData()

    expect(sent).toStrictEqual([{ url: `http://window/${SERVICE}/DeleteCloudData`, body: {} }])
  })

  it('returns the document of the export as the text the server sent', async () => {
    const { client, sent } = createClient(() => answer(read('ExportAccountData.response')))

    expect(await client.exportAccountData()).toBe(
      '{"account":"0123456789abcdef0123456789abcdef","vaults":[]}',
    )
    expect(sent).toStrictEqual([{ url: `http://window/${SERVICE}/ExportAccountData`, body: {} }])
  })

  it('reads from GetOrCreateIdentity whether the backup of the identity is made', async () => {
    const { client, sent } = createClient(() => answer(read('GetOrCreateIdentity.response')))

    expect(read('GetOrCreateIdentity.request')).toStrictEqual({ isReadOnly: false })
    expect(await client.getOrCreateIdentity()).toBe(false)
    expect(await client.isBackedUp()).toBe(false)
    expect(sent.map((one) => one.body)).toStrictEqual([{ isReadOnly: false }, { isReadOnly: true }])
    expect(sent[0]?.url).toBe(`http://window/${SERVICE}/GetOrCreateIdentity`)
  })

  it('throws an error with the code of a failed call', async () => {
    const { client } = createClient(
      () =>
        new Response(JSON.stringify({ code: 'unavailable', message: 'down' }), {
          status: 503,
          headers: { 'Content-Type': 'application/json' },
        }),
    )

    await expect(client.deleteCloudData()).rejects.toMatchObject({ code: 'unavailable' })
  })
})
