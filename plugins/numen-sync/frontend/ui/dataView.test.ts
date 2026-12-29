import { describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { shallowRef } from 'vue'
import { createMockHostServices } from '@numen/plugin-sdk/testing'
import { setLanguage } from '@numen/ui'
import type { DataClient, SyncedData } from '../vaults/api/data'
import { createDataView } from './dataView'

const EMBEDDINGS: SyncedData = {
  owner: 'sample.search',
  id: 'embeddings',
  titles: { en: 'Embeddings', ru: 'Эмбеддинги' },
  descriptions: { en: 'Data for search by meaning' },
  isOn: true,
}

const createClient = (declared: readonly SyncedData[]) => {
  let entries = declared
  return {
    listSyncedData: vi.fn<DataClient['listSyncedData']>(() => Promise.resolve({ entries })),
    setSyncedData: vi.fn<DataClient['setSyncedData']>(({ isOn }) => {
      entries = entries.map((one) => ({ ...one, isOn }))
      return Promise.resolve()
    }),
  }
}

const mountView = async (client: DataClient) => {
  const view = mount(createDataView(createMockHostServices(), client, { change: shallowRef() }))
  await flushPromises()
  return view
}

describe('synced data settings view', () => {
  it('shows each entry in the language of the window, in English where it has none', async () => {
    setLanguage('ru')
    const view = await mountView(createClient([EMBEDDINGS]))

    expect(view.text()).toContain('Эмбеддинги')
    expect(view.text()).toContain('Data for search by meaning')
    setLanguage('en')
    view.unmount()
  })

  it('keeps the switch of an entry that is turned off', async () => {
    const client = createClient([EMBEDDINGS])
    const view = await mountView(client)

    await view.get('[role="switch"]').trigger('click')

    expect(client.setSyncedData).toHaveBeenCalledWith({
      owner: 'sample.search',
      id: 'embeddings',
      isOn: false,
    })
    expect(view.get('[role="switch"]').attributes('aria-checked')).toBe('false')
    view.unmount()
  })

  it('sends quick switches one after another', async () => {
    const client = createClient([EMBEDDINGS])
    const answers: (() => void)[] = []
    client.setSyncedData.mockImplementation(
      () => new Promise<void>((resolve) => answers.push(resolve)),
    )
    const view = await mountView(client)

    await view.get('[role="switch"]').trigger('click')
    await view.get('[role="switch"]').trigger('click')
    await flushPromises()

    expect(client.setSyncedData).toHaveBeenCalledTimes(1)
    answers[0]!()
    await flushPromises()
    expect(client.setSyncedData.mock.calls.map(([sent]) => sent.isOn)).toStrictEqual([false, true])
    view.unmount()
  })

  it('shows nothing while nothing is declared', async () => {
    const view = await mountView(createClient([]))

    expect(view.find('[role="switch"]').exists()).toBe(false)
    view.unmount()
  })
})
