import type { JsonObject } from '@/shared/api/json'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import { flushPromises, mount } from '@vue/test-utils'
import { NumberField, Select, Slider, Switch } from '@numen/ui'
import PluginDetail from './PluginDetail.vue'
import SettingRow from '@/shared/ui/setting-row/SettingRow.vue'
import { createInstallation, createPluginInfo } from '@/testing/settings/installation'
import type { Installation } from '../../types'
import { getSettingAt as at } from '@/testing/settings/settingAt'
import type { PluginInfo, SettingEdit } from '@/entities/settings'
import type { PluginHealthItem } from '@/entities/plugin'
import { WORDS as words } from '../../words'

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

const createDetail = (
  plugin: PluginInfo,
  file: JsonObject = {},
  platform?: string,
  attachTo?: HTMLElement,
  health: readonly PluginHealthItem[] = [],
  getReadme?: (pluginId: string) => Promise<string>,
) => {
  const recordedWrites: SettingEdit[] = []
  const retryPlugin = vi.fn()
  const runCommand = vi.fn()
  const installation: Installation = createInstallation({
    items: ref(health),
    runCommand,
    getSetting: (path) => at(file, path),
    write: (edits) => {
      recordedWrites.push(...edits)
    },
    retryPlugin,
    plugins: ref([plugin]),
    ...(platform ? { getPlatform: () => platform } : {}),
    ...(getReadme ? { getReadme } : {}),
  })
  const wrapper = mount(PluginDetail, {
    props: {
      settings: installation.settings,
      manager: installation.plugin,
      connections: installation.connections,
      plugin,
    },
    ...(attachTo ? { attachTo } : {}),
  })
  return {
    wrapper,
    recordedWrites,
    retryPlugin,
    runCommand,
    installation,
  }
}

describe('PluginDetail', () => {
  it('renders plugin headline information', () => {
    const plugin = createPluginInfo('test.plugin', 'Super Engine', {
      version: '1.2.3',
      description: 'Engine description text',
    })
    const { wrapper } = createDetail(plugin)

    expect(wrapper.get('h2').text()).toBe('Super Engine')
    expect(wrapper.text()).toContain('v1.2.3')
    expect(wrapper.text()).toContain('Engine description text')
  })

  it('goes back from the Settings crumb', async () => {
    const plugin = createPluginInfo('test.plugin', 'Super Engine')
    const { wrapper } = createDetail(plugin)

    await wrapper.get('nav button').trigger('click')
    expect(wrapper.emitted('back')).toHaveLength(1)
  })

  it('toggles master enabled switch and writes setting', async () => {
    const plugin = createPluginInfo('test.plugin', 'Super Engine')
    const { wrapper, recordedWrites } = createDetail(plugin)

    const masterSwitch = wrapper.getComponent(Switch)
    expect(masterSwitch.props('modelValue')).toBe(true)

    masterSwitch.vm.$emit('update:modelValue', false)

    expect(recordedWrites).toStrictEqual([{ at: ['test.plugin', 'enabled'], value: 'false' }])
  })

  it('reads master enabled switch state when disabled in settings', () => {
    const plugin = createPluginInfo('test.plugin', 'Super Engine')
    const { wrapper } = createDetail(plugin, {
      'test.plugin': { enabled: false },
    })

    const masterSwitch = wrapper.getComponent(Switch)
    expect(masterSwitch.props('modelValue')).toBe(false)
  })

  it('renders the failure card, shows its detail and calls retryPlugin', async () => {
    const plugin = createPluginInfo('test.plugin', 'Super Engine')
    const { wrapper, retryPlugin } = createDetail(plugin, {}, undefined, undefined, [
      {
        pluginId: 'test.plugin',
        key: 'start',
        severity: 'error',
        text: 'Timed out while starting',
        detail: 'handshake timeout after 10s',
        params: {},
        action: { command: 'app:settings.open', values: { plugin: 'test.plugin' }, title: '' },
      },
    ])

    const stoppedCard = wrapper.get('[role="alert"]')
    expect(stoppedCard.text()).toContain('Timed out while starting')
    expect(stoppedCard.text()).not.toContain('handshake timeout after 10s')

    const buttons = stoppedCard.findAll('button')
    await buttons.find((btn) => btn.text() === words.pluginShowDetails)!.trigger('click')
    expect(stoppedCard.get('.plugin-notice__detail').text()).toBe('handshake timeout after 10s')

    await buttons.find((btn) => btn.text() === words.pluginRetry)!.trigger('click')
    expect(retryPlugin).toHaveBeenCalledExactlyOnceWith('test.plugin')
  })

  it('handles declarative settings controls: Switch, NumberField, Slider, Select, text input', async () => {
    const plugin = createPluginInfo('test.plugin', 'Super Engine', {
      settings: [
        {
          key: 'autoStart',
          type: 'boolean',
          title: 'Auto Start',
          description: 'Start automatically',
          default: false,
        },
        {
          key: 'retryCount',
          type: 'number',
          title: 'Retry Count',
          description: 'Number of retries',
          default: 3,
          min: 1,
          max: 10,
        },
        {
          key: 'confidence',
          type: 'range',
          title: 'Confidence Threshold',
          description: 'Range from 0 to 100',
          default: 80,
          min: 0,
          max: 100,
        },
        {
          key: 'logLevel',
          type: 'enum',
          title: 'Log Level',
          description: 'Severity level',
          default: 'info',
          options: [
            { value: 'debug', title: '', detail: '' },
            { value: 'info', title: '', detail: '' },
            { value: 'warn', title: '', detail: '' },
            { value: 'error', title: '', detail: '' },
          ],
        },
        {
          key: 'endpoint',
          type: 'string',
          title: 'API Endpoint',
          description: 'Server URL',
          default: 'https://api.example.com',
        },
      ],
    })
    const { wrapper, recordedWrites } = createDetail(plugin)

    // Switch
    const rows = wrapper.findAllComponents(SettingRow)
    const booleanRow = rows.find((r) => r.props('at') === 'test.plugin-autoStart')
    expect(booleanRow).toBeDefined()
    const switchComp = booleanRow!.findComponent(Switch)
    expect(switchComp.props('modelValue')).toBe(false)
    switchComp.vm.$emit('update:modelValue', true)
    expect(recordedWrites).toContainEqual({
      at: ['test.plugin', 'autoStart'],
      value: 'true',
    })

    // NumberField
    const numberRow = rows.find((r) => r.props('at') === 'test.plugin-retryCount')
    expect(numberRow).toBeDefined()
    const numberComp = numberRow!.findComponent(NumberField)
    expect(numberComp.props('modelValue')).toBe(3)
    numberComp.vm.$emit('commit', 5)
    expect(recordedWrites).toContainEqual({
      at: ['test.plugin', 'retryCount'],
      value: '5',
    })

    // Slider
    const rangeRow = rows.find((r) => r.props('at') === 'test.plugin-confidence')
    expect(rangeRow).toBeDefined()
    const sliderComp = rangeRow!.findComponent(Slider)
    expect(sliderComp.props('modelValue')).toBe(80)
    expect(rangeRow!.find('.settings__slider-value').text()).toBe('80')
    sliderComp.vm.$emit('commit', 90)
    expect(recordedWrites).toContainEqual({
      at: ['test.plugin', 'confidence'],
      value: '90',
    })

    // Select
    const enumRow = rows.find((r) => r.props('at') === 'test.plugin-logLevel')
    expect(enumRow).toBeDefined()
    const selectComp = enumRow!.findComponent(Select)
    expect(selectComp.props('modelValue')).toBe('info')
    selectComp.vm.$emit('update:modelValue', 'debug')
    expect(recordedWrites).toContainEqual({
      at: ['test.plugin', 'logLevel'],
      value: '"debug"',
    })

    // Text Input
    const textRow = rows.find((r) => r.props('at') === 'test.plugin-endpoint')
    expect(textRow).toBeDefined()
    const textInput = textRow!.find('.settings__text-input')
    expect((textInput.element as HTMLInputElement).value).toBe('https://api.example.com')
    await textInput.setValue('https://custom.example.com')
    await textInput.trigger('change')
    expect(recordedWrites).toContainEqual({
      at: ['test.plugin', 'endpoint'],
      value: '"https://custom.example.com"',
    })
  })

  it('keeps the text being typed when the settings are drawn again before it is written', async () => {
    const plugin = createPluginInfo('test.plugin', 'Super Engine', {
      settings: [
        { key: 'endpoint', type: 'string', title: 'Endpoint', description: '', default: '' },
      ],
    })
    const { wrapper, recordedWrites } = createDetail(plugin)
    const input = wrapper.find<HTMLInputElement>('.settings__text-input')
    input.element.value = 'http://127.0.0.1:9/v1'
    await input.trigger('input')

    await wrapper.setProps({ plugin: { ...plugin } })
    expect(wrapper.find<HTMLInputElement>('.settings__text-input').element.value).toBe(
      'http://127.0.0.1:9/v1',
    )

    await wrapper.find('.settings__text-input').trigger('change')
    expect(recordedWrites).toStrictEqual([
      { at: ['test.plugin', 'endpoint'], value: '"http://127.0.0.1:9/v1"' },
    ])
  })

  it('opens a plugin without settings on About, with no Settings tab, and keeps its switch', () => {
    const plugin = createPluginInfo('test.empty', 'Empty Plugin')
    const { wrapper } = createDetail(plugin)

    expect(wrapper.get('h2').text()).toBe('Empty Plugin')
    expect(wrapper.findComponent(Switch).exists()).toBe(true)
    expect(wrapper.findAll('[role="tab"]').map((one) => one.text())).not.toContain(
      words.pluginTabs.settings,
    )
    expect(wrapper.get('[role="tab"][aria-selected="true"]').text()).toBe(words.pluginTabs.about)
  })

  it('puts the path first, above the title, with the Settings crumb the first button', () => {
    const { wrapper } = createDetail(createPluginInfo('test.plugin', 'Super Engine'))
    const buttons = wrapper.findAll('button')
    expect(buttons[0]?.text()).toBe(words.settings)
    expect(wrapper.find('button[aria-label="Back"]').exists()).toBe(false)
  })

  it('opens on Settings and draws the README on About without its title and comments', async () => {
    const { wrapper } = createDetail(
      createPluginInfo('a', 'Super Engine', {
        description: 'Fallback',
        settings: [{ key: 'zoom', type: 'number', title: 'Zoom', description: '', default: 3 }],
      }),
      {},
      undefined,
      undefined,
      [],
      async () =>
        '# Super Engine\n\nShort summary line.\n\n<!-- more -->\n\nDetailed documentation body.',
    )
    await flushPromises()

    expect(wrapper.get('[role="tab"][aria-selected="true"]').text()).toBe('Settings')
    await wrapper
      .findAll('[role="tab"]')
      .find((one) => one.text() === 'About')!
      .trigger('click')

    const panel = wrapper.get('[role="tabpanel"]')
    expect(panel.text()).toContain('Short summary line.')
    expect(panel.text()).toContain('Detailed documentation body.')
    expect(panel.text()).not.toContain('Super Engine')
    expect(panel.html()).not.toContain('more')
  })

  it('draws the screenshot of the README on About from the files the window serves of the plugin', async () => {
    const { wrapper } = createDetail(
      createPluginInfo('md.numen.sync', 'Numen Sync'),
      {},
      undefined,
      undefined,
      [],
      async () =>
        '# Numen Sync\n\n<picture>\n  <source media="(prefers-color-scheme: dark)" srcset="screenshots/sync-dark.webp">\n  <img alt="The window while syncing" src="screenshots/sync-light.webp">\n</picture>',
    )
    await flushPromises()

    const panel = wrapper.get('[role="tabpanel"]')
    expect(panel.findAll('img').map((one) => one.attributes('src'))).toStrictEqual([
      '/plugin-pictures/md.numen.sync/screenshots/sync-light.webp',
      '/plugin-pictures/md.numen.sync/screenshots/sync-dark.webp',
    ])
    expect(panel.text()).not.toContain('<picture>')
  })

  it('offers no Show details when the failure detail is empty', () => {
    const start: PluginHealthItem = {
      pluginId: 'a',
      key: 'start',
      severity: 'error',
      text: 'Failed to start',
      detail: '',
      params: {},
    }
    const { wrapper } = createDetail(createPluginInfo('a', 'A'), {}, undefined, undefined, [start])
    const card = wrapper.get('[role="alert"]')
    expect(card.findAll('button').map((one) => one.text())).toStrictEqual([words.pluginRetry])
  })
})

describe('PluginDetail with a health item', () => {
  const ATLAS = createPluginInfo('org.example.atlas', 'Atlas', {
    settings: [
      {
        key: 'source',
        type: 'enum',
        title: 'Source',
        description: 'Where the atlas reads its maps',
        default: 'local',
        options: [
          { value: 'local', title: 'Local maps', detail: '' },
          { value: 'connection', title: 'Connection', detail: '' },
        ],
      },
      { key: 'zoom', type: 'number', title: 'Zoom', description: '', default: 3 },
    ],
  })
  const CONNECTION: PluginHealthItem = {
    pluginId: 'org.example.atlas',
    key: 'connection',
    severity: 'error',
    text: 'Choose a connection',
    detail: 'The atlas has no connection to ask.',
    params: {},
    action: {
      command: 'app:settings.open',
      values: { plugin: 'org.example.atlas', setting: 'source' },
      title: '',
    },
  }

  it('shows the item in a notice with its detail behind a toggle and runs its fix with its values', async () => {
    const { wrapper, runCommand } = createDetail(ATLAS, {}, undefined, undefined, [CONNECTION])
    const bar = wrapper.get('[role="alert"]')

    expect(bar.text()).toContain('Choose a connection')
    expect(bar.text()).not.toContain('The atlas has no connection to ask.')
    const buttons = bar.findAll('button')
    await buttons.find((one) => one.text() === words.pluginShowDetails)!.trigger('click')
    expect(bar.text()).toContain('The atlas has no connection to ask.')
    await buttons[0]!.trigger('click')

    expect(runCommand).toHaveBeenCalledExactlyOnceWith('app:settings.open', {
      plugin: 'org.example.atlas',
      setting: 'source',
    })
  })

  it('marks the setting the fix names and no other', () => {
    const { wrapper } = createDetail(ATLAS, {}, undefined, undefined, [CONNECTION])

    const marked = wrapper.findAllComponents(SettingRow).filter((one) => one.props('isMarked'))
    expect(marked.map((one) => one.props('name'))).toStrictEqual(['Source'])
  })
})
