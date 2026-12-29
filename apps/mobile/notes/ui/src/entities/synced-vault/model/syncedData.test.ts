import { afterEach, describe, expect, it } from 'vitest'
import { setLanguage } from '@numen/ui'
import { createSyncApi } from '../api/syncService'
import { createPluginCaller } from '@/shared/api/pluginService'
import { createPluginFetch, PluginRefusal } from '@/shared/testing/pluginFetch'
import { PHONE_VAULT_ID, SYNC_SERVICE } from '@/shared/testing/syncWire'
import { createSyncedData } from './syncedData'

const ENTRY = {
  owner: 'sample.search',
  id: 'embeddings',
  titles: { en: 'Embeddings', ru: 'Эмбеддинги' },
  descriptions: { en: 'Data for search by meaning' },
  isOn: true,
}

function createData(answers: Parameters<typeof createPluginFetch>[0]) {
  const plugin = createPluginFetch(answers)
  const caller = createPluginCaller('http://127.0.0.1:41234', 't0ken', plugin.fetch)
  return {
    plugin,
    data: createSyncedData(createSyncApi(caller, SYNC_SERVICE, () => PHONE_VAULT_ID)),
  }
}

const settle = (): Promise<void> => new Promise((resolve) => setTimeout(resolve))

afterEach(() => setLanguage('en'))

describe('synced data on the phone', () => {
  it('shows each entry in the language of the phone, in English where it has none', async () => {
    const { data } = createData({ ListSyncedData: { entries: [ENTRY] } })

    data.load()
    await settle()
    setLanguage('ru')

    expect(data.rows.value.map((row) => [row.title, row.description])).toStrictEqual([
      ['Эмбеддинги', 'Data for search by meaning'],
    ])
  })

  it('sends quick switches of an entry in order and shows the one that is kept', async () => {
    let kept = ENTRY
    const { data, plugin } = createData({
      ListSyncedData: () => ({ entries: [kept] }),
      SetSyncedData: (body: unknown) => {
        kept = { ...kept, isOn: (body as { isOn: boolean }).isOn }
        return {}
      },
    })
    data.load()
    await settle()

    data.toggle(data.rows.value[0]!, false)
    data.toggle(data.rows.value[0]!, true)
    data.toggle(data.rows.value[0]!, false)
    data.load()
    await settle()
    await settle()

    expect(data.rows.value[0]?.isOn).toBe(false)
    expect(plugin.getRequests('SetSyncedData').map((sent) => sent.body)).toStrictEqual(
      [false, true, false].map((isOn) => ({ owner: 'sample.search', id: 'embeddings', isOn })),
    )
  })

  it('shows the switch as it is kept and says why when it cannot be changed', async () => {
    const { data } = createData({
      ListSyncedData: { entries: [ENTRY] },
      SetSyncedData: new PluginRefusal('internal', 'the disk is full', 500),
    })
    data.load()
    await settle()

    data.toggle(data.rows.value[0]!, false)
    await settle()

    expect(data.rows.value[0]?.isOn).toBe(true)
    expect(data.problem.value).toContain('the disk is full')
  })
})
