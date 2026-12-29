import { describe, expect, it } from 'vitest'
import { createApi } from '@numen/plugin-sdk'
import { SERVICE } from '../../api/call'
import { createDataClient } from './data'

const fixtures = import.meta.glob('../../../testdata/api/*.json', {
  eager: true,
  import: 'default',
}) as Record<string, unknown>

const read = (name: string): unknown => fixtures[`../../../testdata/api/${name}.json`]

const createClient = (respond: () => Response) => {
  const sent: unknown[] = []
  const client = createDataClient(
    createApi(SERVICE, {
      origin: 'http://window',
      fetch: async (_, init) => {
        sent.push(JSON.parse(String(init?.body)))
        return respond()
      },
    }),
  )
  return { client, sent }
}

describe('the client of the synced data', () => {
  it('reads the entries the backend lists', async () => {
    const { client } = createClient(() => Response.json(read('ListSyncedData.response')))

    expect(await client.listSyncedData()).toStrictEqual(read('ListSyncedData.response'))
  })

  it('answers no entry on a device with no identity', async () => {
    const { client } = createClient(() =>
      Response.json({ code: 'requirement_unmet', message: 'needs identity' }, { status: 503 }),
    )

    expect(await client.listSyncedData()).toStrictEqual({ entries: [] })
  })

  it('turns an entry off by its owner and id', async () => {
    const { client, sent } = createClient(() => Response.json({}))

    await client.setSyncedData({ owner: 'sample.search', id: 'embeddings', isOn: false })

    expect(sent).toStrictEqual([read('SetSyncedData.request')])
  })
})
