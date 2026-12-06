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
  it('renders Official mark for md.numen.* plugins', () => {
    const wrapper = mount(PluginHeader, {
      props: { plugin: createPlugin({ id: 'md.numen.notes', name: 'Notes' }) },
    })
    const official = wrapper.find('.plugin-marks__item--official')
    expect(official.exists()).toBe(true)
    expect(official.attributes('aria-label')).toBe('Official')
    expect(wrapper.find('.plugin-marks__item--verified').exists()).toBe(false)
  })

  it('renders clickable Verified build mark when provenance is present', () => {
    const commitUrl = 'https://github.com/someone/demo/tree/abcdef1234567890'
    const wrapper = mount(PluginHeader, {
      props: {
        plugin: createPlugin({
          id: 'md.numen.notes',
          provenance: { commit: 'abcdef1234567890', commitUrl },
        }),
      },
    })
    expect(wrapper.find('.plugin-marks__item--official').exists()).toBe(true)
    const verified = wrapper.find('a.plugin-marks__item--verified')
    expect(verified.exists()).toBe(true)
    expect(verified.attributes('aria-label')).toBe('Verified build')
    expect(verified.attributes('href')).toBe(commitUrl)
  })

  it('renders no marks for an unverified third-party plugin', () => {
    const wrapper = mount(PluginHeader, {
      props: { plugin: createPlugin() },
    })
    expect(wrapper.find('.plugin-marks__item--official').exists()).toBe(false)
    expect(wrapper.find('.plugin-marks__item--verified').exists()).toBe(false)
    expect(wrapper.find('.plugin-marks__item--alert').exists()).toBe(false)
  })

  it('renders Security alert mark when auditStatus is fail', () => {
    const wrapper = mount(PluginHeader, {
      props: { plugin: createPlugin({ auditStatus: 'fail' }) },
    })
    const alert = wrapper.find('.plugin-marks__item--alert')
    expect(alert.exists()).toBe(true)
    expect(alert.attributes('role')).toBe('img')
    expect(alert.attributes('aria-label')).toBe('Security alert')
  })

  it('renders Security alert mark when plugin is revoked', () => {
    const wrapper = mount(PluginHeader, {
      props: {
        plugin: createPlugin({ revocationReason: 'Sends opened books away', auditStatus: 'pass' }),
      },
    })
    const alert = wrapper.find('.plugin-marks__item--alert')
    expect(alert.exists()).toBe(true)
    expect(alert.attributes('aria-label')).toBe('Security alert')
  })
})
