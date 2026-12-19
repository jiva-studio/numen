/**
 * The identity method of the service as Numen Sync calls it: the fixtures of testdata/api are the JSON the Go messages
 * encode to.
 */
import { describe, expect, it } from 'vitest'
import { createApi } from '@numen/plugin-sdk'
import { SERVICE } from '../../api/call'
import { createIdentityClient } from './identity'

const fixtures = import.meta.glob('../../../testdata/api/*.json', {
  eager: true,
  import: 'default',
}) as Record<string, unknown>

const ORIGIN = 'http://window'

const read = (name: string): unknown => fixtures[`../../../testdata/api/${name}.json`]

const createClient = (respond: () => Response) => {
  const sent: { url: string; body: unknown }[] = []
  const client = createIdentityClient(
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

describe('the identity client of Numen Sync', () => {
  it('reads from GetOrCreateIdentity whether the backup of the identity is made', async () => {
    const { client, sent } = createClient(() => Response.json(read('GetOrCreateIdentity.response')))

    expect(read('GetOrCreateIdentity.request')).toStrictEqual({ isReadOnly: false })
    expect(await client.getOrCreateIdentity()).toBe(false)
    expect(await client.isBackedUp()).toBe(false)
    expect(sent.map((one) => one.body)).toStrictEqual([{ isReadOnly: false }, { isReadOnly: true }])
    expect(sent[0]?.url).toBe(`${ORIGIN}/${SERVICE}/GetOrCreateIdentity`)
  })

  it('answers no backup while the backend does not run', async () => {
    const { client } = createClient(() =>
      Response.json({ code: 'not_started', message: 'not running' }, { status: 503 }),
    )

    expect(await client.isBackedUp()).toBe(false)
  })
})
