import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import PluginHeader from './PluginHeader.vue'
import type { ManagedPlugin } from './plugins'

const createPlugin = (overrides: Partial<ManagedPlugin> = {}): ManagedPlugin => ({
  id: 'org.example.demo',
  name: 'Demo',
  version: '1.0.0',
  description: 'A demo plugin.',
  category: 'tools',
  feature: 'demo',
  tabKinds: [],
  info: undefined,
  ...overrides,
})

describe('PluginHeader badges', () => {
  it('renders Official badge for md.numen.* plugins', () => {
    const wrapper = mount(PluginHeader, {
      props: { plugin: createPlugin({ id: 'md.numen.notes', name: 'Notes' }) },
    })
    expect(wrapper.find('.plugin-header__badge--official').text()).toBe('Official')
    expect(wrapper.find('.plugin-header__badge--verified').exists()).toBe(false)
  })

  it('renders clickable Verified build link when provenance is present', () => {
    const commitUrl = 'https://github.com/someone/demo/tree/abcdef1234567890'
    const wrapper = mount(PluginHeader, {
      props: {
        plugin: createPlugin({
          id: 'md.numen.notes',
          provenance: { commit: 'abcdef1234567890', commitUrl },
        }),
      },
    })
    expect(wrapper.find('.plugin-header__badge--official').exists()).toBe(true)
    const verified = wrapper.find('a.plugin-header__badge--verified')
    expect(verified.exists()).toBe(true)
    expect(verified.text()).toBe('Verified build')
    expect(verified.attributes('href')).toBe(commitUrl)
  })

  it('renders no badges for an unverified third-party plugin', () => {
    const wrapper = mount(PluginHeader, {
      props: { plugin: createPlugin() },
    })
    expect(wrapper.find('.plugin-header__badge--official').exists()).toBe(false)
    expect(wrapper.find('.plugin-header__badge--verified').exists()).toBe(false)
  })
})
