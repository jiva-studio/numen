import { describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import type { IndexStats, SearchHost } from '@numen/plugin-sdk'
import { createMockHostServices, createMockPluginContext } from '@numen/plugin-sdk/testing'
import { activate, STATS_VIEW } from './index'
import type { Timer } from './model/stats'

const STATS: IndexStats = {
  recipe: 'local|bge-m3|1024|512|mean|int8@0.4',
  model: 'bge-m3',
  dimensions: 1024,
  chunkCount: 13100,
  vectorCount: 12480,
  sourceCount: 84,
  extensions: [
    { extension: 'md', sourceCount: 70, chunkCount: 4100 },
    { extension: 'pdf', sourceCount: 9, chunkCount: 7000 },
  ],
  databaseBytes: 73400320,
  vectorBytes: 52428800,
}

const flush = async () => {
  for (let i = 0; i < 5; i++) await Promise.resolve()
}

const setup = (answer: IndexStats) => {
  const waits: Array<{ run: () => void; delayMs: number; id: number }> = []
  const timer: Timer = {
    set: (run, delayMs) => {
      waits.push({ run, delayMs, id: waits.length })
      return waits.length - 1
    },
    clear: (handle) => {
      const index = waits.findIndex((one) => one.id === handle)
      if (index !== -1) waits.splice(index, 1)
    },
  }
  const get = vi.fn<SearchHost['getIndexStats']>(async () => ({ ok: true, value: answer }))
  const context = createMockPluginContext({ pluginId: 'md.numen.tools.index.stats' })
  const host = createMockHostServices({
    search: { getIndexStats: get, searchNames: vi.fn(), searchText: vi.fn() },
  })
  activate(context, host, {
    timer,
    activity: { isActive: () => true, onActive: () => () => undefined },
    clock: { now: () => Date.UTC(2026, 10, 2, 12) },
  })
  return { context, host, get, waits }
}

describe('the index stats frontend', () => {
  it('draws the counts by kind the host reads in the popover', async () => {
    const { context } = setup(STATS)
    await flush()
    const wrapper = mount(context.getRegisteredSlotViews()[0]?.component as never, {
      attachTo: document.body,
    })

    await wrapper.find('.index-stats__trigger').trigger('click')

    const rows = wrapper.findAll('.index-popover__row').map((one) => one.text())
    expect(rows).toContainEqual(expect.stringMatching(/Waiting for a vector\s*620/))
    expect(rows).toContainEqual(expect.stringMatching(/PDF\s*7.000 chunks · 9 files/))
    wrapper.unmount()
  })

  it('shows the index as unavailable where the window lends no search index', async () => {
    const context = createMockPluginContext({ pluginId: 'md.numen.tools.index.stats' })
    activate(context, createMockHostServices(), {
      timer: { set: () => 0, clear: () => undefined },
      activity: { isActive: () => true, onActive: () => () => undefined },
      clock: { now: () => 0 },
    })
    await flush()

    const wrapper = mount(context.getRegisteredSlotViews()[0]?.component as never)

    expect(wrapper.find('.index-stats__trigger').text()).toBe('⬡–')
  })

  it('registers the status view the manifest declares', () => {
    const { context } = setup(STATS)

    expect(STATS_VIEW).toBe('stats')
    expect(context.getRegisteredSlotViews().map((one) => one.id)).toEqual(['stats'])
  })

  it('reads the index from the host once when it starts, draws the count and sets no timer', async () => {
    const { context, get, waits } = setup(STATS)
    await flush()

    const wrapper = mount(context.getRegisteredSlotViews()[0]?.component as never)

    expect(get).toHaveBeenCalledTimes(1)
    expect(waits).toEqual([])
    expect(wrapper.find('.index-stats__trigger').text()).toMatch(/^⬡12.480$/)
  })

  it('reads the index again when a note of the vault changes', async () => {
    const { host, get } = setup(STATS)
    await flush()

    host.events.emitVaultChange({ paths: ['Garden/Roses.md'] })
    await flush()

    expect(get).toHaveBeenCalledTimes(2)
  })

  it('reads the index again when a background task of the window starts', async () => {
    const { host, get } = setup(STATS)
    await flush()

    host.work.backgroundTasks.setTasks([
      {
        id: 'indexing',
        label: 'Indexing',
        about: '',
        state: 'running',
        progress: { completedCount: 0, total: 0, counting: '' },
        error: '',
        allowed: { cancel: true, retry: false },
        actionLabel: '',
      },
    ])
    await flush()

    expect(get).toHaveBeenCalledTimes(2)
  })

  it('asks every two seconds while the popover is open, and stops when it closes', async () => {
    const { context, waits } = setup(STATS)
    await flush()
    const wrapper = mount(context.getRegisteredSlotViews()[0]?.component as never, {
      attachTo: document.body,
    })

    await wrapper.find('.index-stats__trigger').trigger('click')
    expect(waits.map((one) => one.delayMs)).toEqual([2000])

    await wrapper.find('.index-stats__trigger').trigger('click')
    expect(waits).toEqual([])
    wrapper.unmount()
  })

  it('stops asking when the view goes with the popover open', async () => {
    const { context, waits } = setup(STATS)
    await flush()
    const wrapper = mount(context.getRegisteredSlotViews()[0]?.component as never, {
      attachTo: document.body,
    })
    await wrapper.find('.index-stats__trigger').trigger('click')

    wrapper.unmount()

    expect(waits).toEqual([])
  })

  it('stops asking with the plugin', async () => {
    const { context, waits } = setup(STATS)
    await flush()

    context.dispose()

    expect(waits).toEqual([])
  })
})
