import type { Component } from 'vue'
import type { JsonObject } from '@/shared/api/json'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, ref } from 'vue'
import { flushPromises, mount, type DOMWrapper } from '@vue/test-utils'
import { NumberField, Select } from '@numen/ui'
import PluginDetail from './PluginDetail.vue'
import SettingRow from '@/shared/ui/setting-row/SettingRow.vue'
import { ConnectionRows } from '@/features/connection-settings'
import { createInstallation, createPluginInfo } from '@/testing/settings/installation'
import type { Installation } from '../../types'
import { getSettingAt as at } from '@/testing/settings/settingAt'
import type { PluginInfo, PluginSettingInfo, SettingEdit } from '@/entities/settings'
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

describe('the settings views of a plugin', () => {
  const View = defineComponent({
    props: { pluginId: { type: String, required: true }, values: { type: Object, required: true } },
    emits: ['update:setting'],
    template:
      '<button class="view" :data-plugin="pluginId" :data-values="JSON.stringify(values)" @click="$emit(\'update:setting\', \'floor\', 7)" />',
  })
  const settings = [
    { key: 'model', type: 'string' as const, title: 'Model', description: '', default: 'a' },
    { key: 'floor', type: 'number' as const, title: 'Floor', description: '', default: 1 },
    { key: 'last', type: 'boolean' as const, title: 'Last', description: '', default: true },
  ]
  const views = [
    { id: 'floor', title: 'Floor' },
    { id: 'top', title: 'Top' },
    { id: 'gone', title: 'Gone' },
  ]
  const mountWith = (registered: Record<string, Component>) => {
    const plugin = createPluginInfo('views.plugin', 'Views', { settings, settingsViews: views })
    const recordedWrites: SettingEdit[] = []
    const installation = createInstallation({
      getSetting: (path) => at({ 'views.plugin': { floor: 3 } }, path),
      write: (edits) => {
        recordedWrites.push(...edits)
      },
      getSettingsViews: () =>
        new Map(Object.entries(registered).map(([id, component]) => [id, { component }])),
      plugins: ref([plugin]),
    })
    const wrapper = mount(PluginDetail, {
      props: {
        settings: installation.settings,
        manager: installation.plugin,
        connections: installation.connections,
        plugin,
      },
    })
    return { wrapper, recordedWrites }
  }

  it('draws a registered view before the settings', () => {
    const { wrapper } = mountWith({ top: View })
    const html = wrapper.html()
    expect(html.indexOf('class="view"')).toBeGreaterThan(-1)
    expect(html.indexOf('class="view"')).toBeLessThan(html.indexOf('Model'))
  })

  it('draws nothing for a view the plugin did not register', () => {
    const { wrapper } = mountWith({})
    expect(wrapper.findAll('.view')).toHaveLength(0)
  })

  it('passes the plugin id and the value of every declared setting', () => {
    const { wrapper } = mountWith({ floor: View })
    const view = wrapper.get('.view')
    expect(view.attributes('data-plugin')).toBe('views.plugin')
    expect(JSON.parse(view.attributes('data-values') ?? '')).toStrictEqual({
      model: 'a',
      floor: 3,
      last: true,
    })
  })

  it('writes the setting a view updates', async () => {
    const { wrapper, recordedWrites } = mountWith({ floor: View })
    await wrapper.get('.view').trigger('click')
    expect(recordedWrites).toStrictEqual([{ at: ['views.plugin', 'floor'], value: '7' }])
  })

  it('shows the settings block for a plugin with only views', () => {
    const plugin = createPluginInfo('views.plugin', 'Views', { settingsViews: views })
    const installation = createInstallation({
      getSettingsViews: () => new Map([['top', { component: View }]]),
      plugins: ref([plugin]),
    })
    const wrapper = mount(PluginDetail, {
      props: {
        settings: installation.settings,
        manager: installation.plugin,
        connections: installation.connections,
        plugin,
      },
    })
    expect(wrapper.findAll('.view')).toHaveLength(1)
  })
})

describe('the tab a plugin contributes to its page', () => {
  const Card = defineComponent({ template: '<section class="view-card">Vaults card</section>' })
  const mountSync = () => {
    const plugin = createPluginInfo('sync.plugin', 'Sync', {
      settings: [{ key: 'on', type: 'boolean', title: 'Switched', description: '', default: true }],
      settingsTabs: [{ id: 'sync', title: 'Sync' }],
      settingsViews: [{ id: 'vaults', title: 'Vaults', tab: 'sync' }],
    })
    const installation = createInstallation({
      getSettingsViews: () => new Map([['vaults', { component: Card }]]),
      plugins: ref([plugin]),
    })
    return mount(PluginDetail, {
      props: {
        settings: installation.settings,
        manager: installation.plugin,
        connections: installation.connections,
        plugin,
      },
    })
  }

  it('is listed right after Settings on the plugin page tab strip', () => {
    const labels = mountSync()
      .findAll('[role="tab"]')
      .map((one) => one.text())

    expect(labels.slice(0, 2)).toStrictEqual(['Settings', 'Sync'])
  })

  it('draws its views with no card around them and not the rows', async () => {
    const wrapper = mountSync()
    expect(wrapper.find('.view-card').exists()).toBe(false)

    await wrapper.findAll('[role="tab"]')[1]?.trigger('click')

    const card = wrapper.get('.view-card')
    expect(card.element.closest('.settings-card')).toBeNull()
    expect(wrapper.text()).not.toContain('Switched')
  })
})

describe('the data of a plugin', () => {
  const TRANSCRIBER = createPluginInfo('test.transcriber', 'Transcriber')

  /** A plugin page over a folder of `files` files, which a delete empties or rejects with `problem`. */
  const createDataDetail = async (files: number, problem = '') => {
    let count = files
    const getPluginData = vi.fn(async () => count)
    const deletePluginData = vi.fn(async () => {
      if (problem === '') count = 0
      return problem
    })
    const installation = createInstallation({ getPluginData, deletePluginData })
    const wrapper = mount(PluginDetail, {
      props: {
        settings: installation.settings,
        manager: installation.plugin,
        connections: installation.connections,
        plugin: TRANSCRIBER,
      },
    })
    await flushPromises()
    await wrapper
      .findAll('[role="tab"]')
      .find((one) => one.text() === 'Data')
      ?.trigger('click')
    return { wrapper, getPluginData, deletePluginData }
  }

  const findButton = (wrapper: ReturnType<typeof mount>, text: string) =>
    wrapper.findAll('button').find((one) => one.text() === text)

  it('offers no delete where the folder holds no files', async () => {
    const { wrapper, getPluginData } = await createDataDetail(0)

    expect(getPluginData).toHaveBeenCalledWith('test.transcriber')
    expect(findButton(wrapper, words.pluginDataDelete)).toBeUndefined()
  })

  it('deletes the data only after the person confirms', async () => {
    const { wrapper, deletePluginData } = await createDataDetail(3)
    expect(wrapper.get('[role="tabpanel"]').text()).toContain(words.pluginDataDetail(3))

    await findButton(wrapper, words.pluginDataDelete)!.trigger('click')
    expect(deletePluginData).not.toHaveBeenCalled()
    expect(wrapper.get(`[role="alert"][aria-label="${words.pluginDataDelete}"]`).text()).toContain(
      words.pluginDataAsking('Transcriber', 3),
    )

    await findButton(wrapper, words.pluginDataConfirm)!.trigger('click')
    await flushPromises()
    expect(deletePluginData).toHaveBeenCalledExactlyOnceWith('test.transcriber')
    expect(findButton(wrapper, words.pluginDataDelete)).toBeUndefined()
  })

  it('keeps the data when the person keeps it', async () => {
    const { wrapper, deletePluginData } = await createDataDetail(2)

    await findButton(wrapper, words.pluginDataDelete)!.trigger('click')
    await findButton(wrapper, words.pluginDataKeep)!.trigger('click')

    expect(deletePluginData).not.toHaveBeenCalled()
    expect(wrapper.find('[role="alert"]').exists()).toBe(false)
  })

  it('shows why the data was not deleted', async () => {
    const { wrapper } = await createDataDetail(2, 'the vault is read-only')

    await findButton(wrapper, words.pluginDataDelete)!.trigger('click')
    await findButton(wrapper, words.pluginDataConfirm)!.trigger('click')
    await flushPromises()

    expect(wrapper.findAll('[role="alert"]').map((one) => one.text())).toContain(
      'the vault is read-only',
    )
    expect(findButton(wrapper, words.pluginDataDelete)).toBeDefined()
  })
})

describe('an enum whose value is not offered on this platform', () => {
  const buttons = createPluginInfo('test.plugin', 'Title bar', {
    settings: [
      {
        key: 'buttons',
        type: 'enum',
        title: 'Window buttons',
        description: '',
        default: 'windows',
        options: [
          { value: 'mac', title: 'Left', detail: '' },
          { value: 'windows', title: 'Right', detail: '', when: "app.platform != 'darwin'" },
          { value: 'none', title: 'None', detail: '', when: "app.platform != 'darwin'" },
        ],
      },
    ],
  })

  /** What the closed select shows and what the open list checks, with nothing chosen. */
  const look = async (platform: string, file: JsonObject = {}) => {
    const host = document.createElement('div')
    document.body.append(host)
    const { wrapper, recordedWrites } = createDetail(buttons, file, platform, host)
    const select = wrapper.findComponent(Select)
    const selectedText = wrapper.find('[data-testid="setting-buttons"]').text()
    await select.find('button').trigger('click')
    await flushPromises()
    const checked = [
      ...document.body.querySelectorAll('[role="menuitemradio"][aria-checked="true"]'),
    ].map((one) => one.textContent?.trim())
    wrapper.unmount()
    host.remove()
    return { selectedText, checked, recordedWrites, value: select.props('modelValue') }
  }

  it('shows Left, closed and open, on macOS where the default is Right', async () => {
    const result = await look('darwin')

    expect(result.selectedText).toBe('Left')
    expect(result.checked).toStrictEqual(['Left'])
    expect(result.recordedWrites).toStrictEqual([])
  })

  it('shows Left on macOS where the stored value is None', async () => {
    const result = await look('darwin', { 'test.plugin': { buttons: 'none' } })

    expect(result.selectedText).toBe('Left')
    expect(result.checked).toStrictEqual(['Left'])
    expect(result.recordedWrites).toStrictEqual([])
  })

  it.each(['linux', 'windows'])('shows Right on %s', async (platform) => {
    const result = await look(platform)

    expect(result.selectedText).toBe('Right')
    expect(result.checked).toStrictEqual(['Right'])
  })

  it('shows a stored value that is offered as stored', async () => {
    const result = await look('linux', { 'test.plugin': { buttons: 'none' } })

    expect(result.selectedText).toBe('None')
    expect(result.checked).toStrictEqual(['None'])
  })
})

describe('a setting changed from its default', () => {
  const TUNED = createPluginInfo('test.tuned', 'Tuned', {
    settings: [
      {
        key: 'temperature',
        type: 'number',
        title: 'Temperature',
        description: 'Lower is steadier, higher is more varied',
        default: 0.7,
      },
      { key: 'maxSteps', type: 'number', title: 'Max Steps', description: '', default: 25 },
    ],
  })

  const findResets = (wrapper: ReturnType<typeof createDetail>['wrapper']) =>
    wrapper.findAll('button').filter((one) => one.attributes('aria-label')?.startsWith('Reset'))

  it('offers Reset on its row alone, and Reset writes the default', async () => {
    const { wrapper, recordedWrites } = createDetail(TUNED, {
      'test.tuned': { temperature: 0.4, maxSteps: 25 },
    })

    const resets = findResets(wrapper)
    expect(resets.map((one) => one.attributes('aria-label'))).toStrictEqual([
      'Reset Temperature to its default',
    ])
    await resets[0]!.trigger('click')

    expect(recordedWrites).toStrictEqual([{ at: ['test.tuned', 'temperature'], value: '0.7' }])
  })

  it('offers no Reset while every setting holds its default', () => {
    const { wrapper } = createDetail(TUNED)

    expect(findResets(wrapper)).toHaveLength(0)
  })

  it('describes the control by the whole description the row cuts to one line', () => {
    const { wrapper } = createDetail(TUNED)
    const row = wrapper.findAllComponents(SettingRow)[0]!

    const describedBy = row.getComponent(NumberField).attributes('aria-describedby')
    expect(row.get(`[id="${describedBy}"]`).text()).toBe('Lower is steadier, higher is more varied')
  })

  it('describes no control whose setting has no description', () => {
    const { wrapper } = createDetail(TUNED)
    const row = wrapper.findAllComponents(SettingRow)[1]!

    expect(row.getComponent(NumberField).attributes('aria-describedby')).toBeUndefined()
  })
})

describe('the choice to discover the connections of a plugin', () => {
  const chat = createPluginInfo('org.example.chat', 'Harbor Chat', {
    settings: [
      {
        key: 'agents',
        type: 'connections',
        title: 'Agents',
        description: '',
        default: undefined,
        operations: ['acp.task'],
        max: 5,
        discover: true,
        isShown: true,
      },
    ],
  })

  const findRows = (wrapper: ReturnType<typeof createDetail>['wrapper']) =>
    wrapper.findComponent(ConnectionRows)

  it('discovers while the person has made no choice', () => {
    const { wrapper } = createDetail(chat)

    expect(findRows(wrapper).props('isDiscovering')).toBe(true)
  })

  it('reads the choice the person stored and writes the new one', () => {
    const { wrapper, recordedWrites } = createDetail(chat, {
      'org.example.chat': { discover: { agents: false } },
    })

    expect(findRows(wrapper).props('isDiscovering')).toBe(false)

    findRows(wrapper).vm.$emit('discover', true)

    expect(recordedWrites.map((one) => [one.at, JSON.parse(one.value)])).toStrictEqual([
      [['org.example.chat', 'discover'], { agents: true }],
    ])
  })

  it('marks the connection rows section busy while its setting write is pending', async () => {
    const pending = ref(true)
    const installation = createInstallation({
      isPending: (path) => pending.value && path.join('.') === 'org.example.chat.agents',
      plugins: ref([chat]),
    })
    const wrapper = mount(PluginDetail, {
      props: {
        settings: installation.settings,
        manager: installation.plugin,
        connections: installation.connections,
        plugin: chat,
      },
    })

    expect(findRows(wrapper).props('isPending')).toBe(true)
    expect(findRows(wrapper).get('section.connection-rows').attributes('aria-busy')).toBe('true')

    pending.value = false
    await flushPromises()

    expect(findRows(wrapper).props('isPending')).toBe(false)
    expect(findRows(wrapper).get('section.connection-rows').attributes('aria-busy')).toBeUndefined()
  })
})

describe('PluginDetail setting groups', () => {
  const toggle = (key: string, group?: string): PluginSettingInfo => ({
    key,
    type: 'boolean',
    title: key,
    description: '',
    default: false,
    ...(group ? { group } : {}),
  })
  const namesIn = (root: Pick<DOMWrapper<Element>, 'findAllComponents'> | undefined): string[] =>
    (root?.findAllComponents(SettingRow) ?? []).map((one: { props(key: string): unknown }) =>
      String(one.props('name')),
    )
  const settingGroups = [
    { id: 'look', title: 'Look' },
    { id: 'feel', title: 'Feel' },
  ]

  it('draws each group as an island under its title, in the order of the groups', () => {
    const plugin = createPluginInfo('test.plugin', 'Super Engine', {
      settingGroups,
      settings: [toggle('a', 'feel'), toggle('b', 'look'), toggle('c', 'feel')],
    })
    const { wrapper } = createDetail(plugin)

    const islands = wrapper.findAll('section.island-card')
    expect(islands.map((one) => one.get('h3').text())).toStrictEqual(['Look', 'Feel'])
    expect(namesIn(islands[0])).toStrictEqual(['b'])
    expect(namesIn(islands[1])).toStrictEqual(['a', 'c'])
  })

  it('keeps the settings of no group in a card without a heading above the islands', () => {
    const plugin = createPluginInfo('test.plugin', 'Super Engine', {
      settingGroups,
      settings: [toggle('a', 'look'), toggle('plain')],
    })
    const { wrapper } = createDetail(plugin)

    const card = wrapper.get('.settings-card')
    expect(namesIn(card)).toStrictEqual(['plain'])
    expect(card.find('h3').exists()).toBe(false)
    expect(card.element.compareDocumentPosition(wrapper.get('section.island-card').element)).toBe(
      Node.DOCUMENT_POSITION_FOLLOWING,
    )
  })

  it('draws no card when every setting names a group', () => {
    const plugin = createPluginInfo('test.plugin', 'Super Engine', {
      settingGroups,
      settings: [toggle('a', 'look')],
    })
    const { wrapper } = createDetail(plugin)

    expect(wrapper.find('.settings-card').exists()).toBe(false)
    expect(wrapper.findAll('section.island-card')).toHaveLength(1)
  })

  it('draws no card when the only ungrouped setting is the slots', () => {
    const slots: PluginSettingInfo = {
      key: 'slots',
      type: 'slots',
      title: 'Slots',
      description: '',
      default: [],
    }
    const plugin = createPluginInfo('test.plugin', 'Super Engine', {
      settingGroups,
      settings: [slots, toggle('a', 'look')],
    })
    const { wrapper } = createDetail(plugin)

    expect(wrapper.find('.settings-card').exists()).toBe(false)
    expect(wrapper.findAll('section.island-card')).toHaveLength(1)
  })

  it('draws no island for a group whose settings are all hidden', () => {
    const hidden: PluginSettingInfo = {
      ...toggle('a', 'look'),
      isShown: false,
    }
    const plugin = createPluginInfo('test.plugin', 'Super Engine', {
      settingGroups,
      settings: [hidden, toggle('b', 'feel')],
    })
    const { wrapper } = createDetail(plugin)

    expect(wrapper.findAll('section.island-card h3').map((one) => one.text())).toStrictEqual([
      'Feel',
    ])
  })

  it('draws no island when the plugin declares no group', () => {
    const plugin = createPluginInfo('test.plugin', 'Super Engine', {
      settings: [toggle('a'), toggle('b')],
    })
    const { wrapper } = createDetail(plugin)

    expect(wrapper.find('section.island-card').exists()).toBe(false)
    expect(wrapper.get('.settings-card').findAllComponents(SettingRow)).toHaveLength(2)
  })
})
