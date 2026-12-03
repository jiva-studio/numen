import type { ProcessHost } from '@numen/plugin-loader'
import { mount } from '@vue/test-utils'
import { nextTick } from 'vue'
import { expect, it, vi } from 'vitest'
import PluginProcessDetails from './PluginProcessDetails.vue'

type ProcessUpdate = Parameters<ProcessHost['watch']>[0]

it('shows the details of the selected running plugin until its process stops', async () => {
  let report: ProcessUpdate = () => undefined
  const dispose = vi.fn()
  const processes: ProcessHost = {
    watch: (handler) => {
      report = handler
      return { dispose }
    },
  }
  const model = {
    pluginId: 'org.example.recognition',
    pluginName: 'Recognition',
    startTime: 10,
    lastUseTime: 10,
    leaseCount: 1,
    isInProcess: false,
    health: 'ok' as const,
    healthText: '',
    startedBy: { requester: 'Indexing', reason: 'Read page' },
    holders: [],
    details: [
      { label: 'Layout', value: 'Core ML' },
      { label: 'Layout', value: 'cuda' },
      { label: 'Recognition', value: 'CPU' },
    ],
  }
  const view = mount(PluginProcessDetails, {
    props: {
      pluginId: model.pluginId,
      processes,
    },
  })
  expect(view.text()).toBe('')
  report([model], 10)
  await nextTick()
  expect(view.findAll('li').map((row) => row.text())).toEqual([
    'Layout · Core ML',
    'Layout · cuda',
    'Recognition · CPU',
  ])
  report([{ ...model, details: [] }], 11)
  await nextTick()
  expect(view.text()).toContain('Nothing to report')
  report([{ ...model, pluginId: 'org.example.other' }], 12)
  await nextTick()
  expect(view.text()).toContain('Plugin is stopped')
  expect(view.findAll('li')).toHaveLength(0)
  view.unmount()
  expect(dispose).toHaveBeenCalledOnce()
})
