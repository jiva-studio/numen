import type { ProcessHost } from '@numen/plugin-loader'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import PluginDetail from './PluginDetail.vue'
import { createInstallation, createPluginInfo } from '@/testing/settings/installation'
import type { PluginInfo } from '@/entities/settings'

beforeEach(() => {
  vi.stubGlobal(
    'ResizeObserver',
    class {
      observe = vi.fn()
      unobserve = vi.fn()
      disconnect = vi.fn()
    },
  )
})

afterEach(() => {
  vi.unstubAllGlobals()
})

type PluginProcess = Parameters<Parameters<ProcessHost['watch']>[0]>[0][number]

const ID = 'org.example.reranking'

const createProcess = (details: PluginProcess['details']): PluginProcess => ({
  pluginId: ID,
  pluginName: 'Reranking',
  startTime: 10,
  lastUseTime: 10,
  leaseCount: 1,
  isInProcess: false,
  health: 'ok',
  healthText: '',
  startedBy: { requester: 'Search', reason: 'Rank results' },
  holders: [],
  details,
})

const RUNNING = createProcess([
  { label: 'Model', value: 'Core ML' },
  { label: 'Threads', value: '4' },
])

const SETTING = {
  key: 'auto',
  type: 'boolean' as const,
  title: 'Transcribe automatically',
  description: '',
  default: false,
}

const createDetail = (overrides: Partial<PluginInfo>) => {
  const plugin = createPluginInfo(ID, 'Reranking', {
    compute: { accelerator: true, threads: true },
    ...overrides,
  })
  let report: Parameters<ProcessHost['watch']>[0] = () => undefined
  const dispose = vi.fn()
  const installation = createInstallation({
    plugins: ref([plugin]),
    processes: {
      watch: (handler) => {
        report = handler
        return { dispose }
      },
    },
  })
  const wrapper = mount(PluginDetail, {
    props: {
      settings: installation.settings,
      manager: installation.plugin,
      connections: installation.connections,
      plugin,
    },
  })
  const run = async (running: readonly PluginProcess[]) => {
    report(running, 20)
    await flushPromises()
  }
  const tabs = () => wrapper.findAll('[role="tab"]').map((tab) => tab.text())
  const panel = () => wrapper.get('[role="tabpanel"]')
  const open = async (title: string) => {
    const tab = wrapper.findAll('[role="tab"]').find((one) => one.text() === title)
    await tab?.trigger('click')
  }
  return { wrapper, run, open, tabs, panel, dispose }
}

describe('the Settings tab of a plugin that computes, by its process', () => {
  it('is absent while the plugin is stopped and has no settings, and the page opens on About', async () => {
    const { run, tabs, panel, wrapper } = createDetail({ description: 'Reranks results' })
    await run([])
    expect(tabs()).not.toContain('Settings')
    expect(tabs()[0]).toBe('About')
    expect(wrapper.text()).not.toContain('Plugin is stopped')
    expect(wrapper.text()).not.toContain('Details')
    expect(panel().text()).toContain('Reranks results')
  })

  it('is present while the plugin runs and reports details, and lists them', async () => {
    const { run, open, tabs, panel } = createDetail({})
    await run([RUNNING])
    expect(tabs()[0]).toBe('Settings')
    await open('Settings')
    expect(
      panel()
        .findAll('li')
        .map((row) => row.text()),
    ).toEqual(['Model · Core ML', 'Threads · 4'])
  })

  it('is absent while the plugin runs and reports no details', async () => {
    const { run, tabs } = createDetail({})
    await run([createProcess([])])
    expect(tabs()).not.toContain('Settings')
  })

  it('appears when the plugin starts and leaves the page on the tab the user is on', async () => {
    const { run, tabs, panel } = createDetail({ description: 'Reranks results' })
    await run([])
    expect(tabs()).not.toContain('Settings')
    await run([RUNNING])
    expect(tabs()).toContain('Settings')
    expect(panel().text()).toContain('Reranks results')
  })

  it('goes when the plugin stops and moves a page open on it to About', async () => {
    const { run, open, tabs, panel, wrapper } = createDetail({ description: 'Reranks results' })
    await run([RUNNING])
    await open('Settings')
    expect(wrapper.get('[role="tab"][aria-selected="true"]').text()).toBe('Settings')
    expect(panel().findAll('li')).toHaveLength(2)
    await run([])
    expect(tabs()).not.toContain('Settings')
    expect(wrapper.get('[role="tab"][aria-selected="true"]').text()).toBe('About')
    expect(wrapper.text()).not.toContain('Plugin is stopped')
  })

  it('stays for a stopped plugin that has settings, with the settings and no details row', async () => {
    const { run, tabs, panel } = createDetail({ settings: [SETTING] })
    await run([])
    expect(tabs()[0]).toBe('Settings')
    expect(panel().text()).toContain('Transcribe automatically')
    expect(panel().text()).not.toContain('Details')
    expect(panel().text()).not.toContain('Plugin is stopped')
  })

  it('shows the details above the settings while the plugin runs', async () => {
    const { run, open, panel } = createDetail({ settings: [SETTING] })
    await run([RUNNING])
    await open('Settings')
    expect(panel().text()).toContain('Model · Core ML')
    expect(panel().text()).toContain('Transcribe automatically')
  })

  it('stops following the process when the page closes', async () => {
    const { wrapper, dispose } = createDetail({})
    wrapper.unmount()
    expect(dispose).toHaveBeenCalledOnce()
  })
})
