import { describe, expect, it } from 'vitest'
import { defineComponent, h } from 'vue'
import { mount } from '@vue/test-utils'
import { Button, KeyCap, Switch } from '@numen/ui'
import PluginDetail from './PluginDetail.vue'
import PluginData from './PluginData.vue'
import PluginNotice from './PluginNotice.vue'
import type { PluginContribution, PluginHealth } from './pluginInfo'
import type { PluginDetailProps } from './PluginDetail.types'
import { createAvailablePlugin, createManagedPlugin } from './testing/managed'

const CONTRIBUTIONS: readonly PluginContribution[] = [
  {
    kind: 'commands',
    items: [{ text: 'New note', detail: 'notes.create', keys: 'mod+shift+n' }],
  },
  { kind: 'permissions', items: [{ text: 'vault:read', detail: '', keys: '' }] },
]

const ROOT = '/plugin-pictures/sample.notes/'

const baseProps = (overrides: Partial<PluginDetailProps> = {}): PluginDetailProps => ({
  plugin: createManagedPlugin('sample.notes', 'Notes', {
    version: '2.1.0',
    description: 'Takes notes.',
    contributions: CONTRIBUTIONS,
  }),
  isEnabled: true,
  dataFileCount: 0,
  problem: '',
  canInstall: false,
  hasSettings: false,
  ...overrides,
})

const SettingsStub = defineComponent({
  render: () => h('div', { class: 'settings-stub' }, 'fields'),
})

const mountDetail = (overrides: Partial<PluginDetailProps> = {}, withSettings = false) =>
  mount(PluginDetail, {
    props: baseProps(overrides),
    ...(withSettings ? { slots: { settings: SettingsStub } } : {}),
  })

const getTab = (wrapper: ReturnType<typeof mountDetail>, name: string) =>
  wrapper.findAll('[role="tab"]').find((one) => one.text() === name)

const openTab = async (wrapper: ReturnType<typeof mountDetail>, name: string) => {
  await getTab(wrapper, name)?.trigger('click')
}

const health = (key: string, severity: PluginHealth['severity'], detail = ''): PluginHealth => ({
  key,
  severity,
  text: `The ${key} does not work`,
  detail,
  actionLabel: key === 'connection' ? 'Open settings' : '',
})

describe('PluginDetail', () => {
  it('draws the name, the id, the version and the description', () => {
    const wrapper = mountDetail()

    expect(wrapper.get('h2').text()).toBe('Notes')
    expect(wrapper.text()).toContain('sample.notes')
    expect(wrapper.text()).toContain('v2.1.0')
    expect(wrapper.text()).toContain('Takes notes.')
  })

  it('goes back from the Settings crumb of the path', async () => {
    const wrapper = mountDetail()

    await wrapper.get('nav button').trigger('click')

    expect(wrapper.emitted('back')).toHaveLength(1)
  })

  it('has no back arrow, only the crumbs of the path', () => {
    const wrapper = mountDetail()

    expect(wrapper.find('button[aria-label="Back"]').exists()).toBe(false)
    expect(wrapper.findAll('nav button')).toHaveLength(1)
  })

  it('shows the path from Settings to the plugin, the plugin as the current page', () => {
    const nav = mountDetail().get('nav')

    expect(nav.attributes('aria-label')).toBe('Path')
    expect(nav.findAll('button').map((one) => one.text())).toStrictEqual(['Settings'])
    const current = nav.get('[aria-current="page"]')
    expect(current.text()).toBe('Notes')
    expect(current.element.tagName).toBe('H1')
  })

  it('puts the Enabled label and the switch in the heading, with no running state', () => {
    const header = mountDetail().get('.settings-header')

    expect(header.text()).toContain('Enabled')
    expect(header.text()).not.toContain('Running')
    expect(header.find('[role="switch"]').exists()).toBe(true)
  })

  it('shows the enabled switch of an installed plugin and emits its change', () => {
    const wrapper = mountDetail({ isEnabled: false })
    const toggle = wrapper.getComponent(Switch)

    expect(toggle.props('modelValue')).toBe(false)
    expect(wrapper.get('[role="switch"]').attributes('aria-label')).toBe('Enabled Notes')
    toggle.vm.$emit('update:modelValue', true)

    expect(wrapper.emitted('toggle-enabled')).toStrictEqual([[true]])
  })

  it('opens on Settings, followed by About, Contributes and Code audit, and no Data without data', () => {
    const tabs = mountDetail({ hasSettings: true }).findAll('[role="tab"]')

    expect(tabs.map((one) => one.text())).toStrictEqual([
      'Settings',
      'About',
      'Contributes',
      'Code audit',
    ])
    expect(tabs[0]?.attributes('aria-selected')).toBe('true')
  })

  it('has no Settings tab and opens on About where the plugin has no settings', () => {
    const tabs = mountDetail().findAll('[role="tab"]')

    expect(tabs.map((one) => one.text())).toStrictEqual(['About', 'Contributes', 'Code audit'])
    expect(tabs[0]?.attributes('aria-selected')).toBe('true')
  })

  it('adds the Data tab while the plugin keeps files or their deletion failed', () => {
    expect(getTab(mountDetail({ dataFileCount: 2 }), 'Data')).toBeDefined()
    expect(getTab(mountDetail({ problem: 'read-only' }), 'Data')).toBeDefined()
  })

  it('ties each tab to its panel by id', async () => {
    const wrapper = mountDetail()
    await openTab(wrapper, 'About')

    const tab = getTab(wrapper, 'About')
    const panel = wrapper.get('[role="tabpanel"]')
    expect(tab?.attributes('aria-controls')).toBe(panel.attributes('id'))
    expect(panel.attributes('aria-labelledby')).toBe(tab?.attributes('id'))
  })

  it('moves between the tabs with the arrow keys, Home and End', async () => {
    const wrapper = mountDetail({ hasSettings: true })
    const selected = () => wrapper.get('[role="tab"][aria-selected="true"]').text()

    await wrapper.findAll('[role="tab"]')[0]?.trigger('keydown', { key: 'ArrowRight' })
    expect(selected()).toBe('About')
    await wrapper.findAll('[role="tab"]')[1]?.trigger('keydown', { key: 'End' })
    expect(selected()).toBe('Code audit')
    await wrapper.findAll('[role="tab"]')[3]?.trigger('keydown', { key: 'Home' })
    expect(selected()).toBe('Settings')
    await wrapper.findAll('[role="tab"]')[0]?.trigger('keydown', { key: 'ArrowLeft' })
    expect(selected()).toBe('Code audit')
  })

  it('draws the README on About without its title and its comments', async () => {
    const wrapper = mountDetail({
      readme: { text: '# Notes\n\nSummary.\n\n<!-- more -->\n\nDetails.', fileRoot: ROOT },
    })
    await openTab(wrapper, 'About')

    const panel = wrapper.get('[role="tabpanel"]')
    expect(panel.text()).toContain('Summary.')
    expect(panel.text()).toContain('Details.')
    expect(panel.find('h1').exists()).toBe(false)
    expect(panel.html()).not.toContain('more')
  })

  it('draws the pictures of the README on About from the files of the plugin', async () => {
    const wrapper = mountDetail({
      readme: {
        text: '# Notes\n\n<picture>\n  <source media="(prefers-color-scheme: dark)" srcset="screenshots/note-dark.webp">\n  <img alt="A note" src="screenshots/note-light.webp">\n</picture>',
        fileRoot: ROOT,
      },
    })
    await openTab(wrapper, 'About')

    const panel = wrapper.get('[role="tabpanel"]')
    expect(panel.findAll('img').map((one) => one.attributes('src'))).toStrictEqual([
      `${ROOT}screenshots/note-light.webp`,
      `${ROOT}screenshots/note-dark.webp`,
    ])
    expect(panel.text()).not.toContain('<picture>')
  })

  it('draws the description on About where the plugin has no README', async () => {
    const wrapper = mountDetail()
    await openTab(wrapper, 'About')

    expect(wrapper.get('[role="tabpanel"]').text()).toBe('Takes notes.')
  })

  it('lists each section on Contributes as a titled group with its count, rows and shortcuts', async () => {
    const wrapper = mountDetail({ isApple: true })
    await openTab(wrapper, 'Contributes')

    const panel = wrapper.get('[role="tabpanel"]')
    expect(
      panel.findAll('section').map((one) => [one.get('h3').text(), one.get('header').text()]),
    ).toStrictEqual([
      ['Permissions', 'Permissions1'],
      ['Commands', 'Commands1'],
    ])
    expect(panel.find('dt').exists()).toBe(false)
    expect(panel.text()).toContain('notes.create')
    expect(panel.getComponent(KeyCap).props('keys')).toStrictEqual({
      icons: ['command', 'shift'],
      letter: 'N',
    })
  })

  it('shows a meaning for each permission', async () => {
    const wrapper = mountDetail({
      plugin: createManagedPlugin('sample.perm', 'Perm', {
        contributions: [
          {
            kind: 'permissions',
            items: ['vault:read', 'connections:use:llm.chat', 'odd:thing'].map((text) => ({
              text,
              detail: '',
              keys: '',
            })),
          },
        ],
      }),
    })
    await openTab(wrapper, 'Contributes')

    const text = wrapper.get('[role="tabpanel"]').text()
    expect(text).toContain('vault:read')
    expect(text.indexOf('Read your notes, files and tabs.')).toBeLessThan(
      text.indexOf('vault:read'),
    )
    expect(text).toContain('Read your notes, files and tabs.')
    expect(text).toContain('Call llm.chat through your connections.')
    expect(text).toContain('Access the app does not describe.')
  })

  it('lists the settings the plugin declares with their descriptions', async () => {
    const wrapper = mountDetail({
      plugin: createManagedPlugin('sample.sync', 'Sync', {
        settings: [
          {
            key: 'server',
            type: 'string',
            title: 'Server',
            description: 'The address of the sync server.',
            default: '',
          },
        ],
      }),
    })
    await openTab(wrapper, 'Contributes')

    const [settings] = wrapper.get('[role="tabpanel"]').findAll('section')
    expect(settings?.get('h3').text()).toBe('Settings')
    expect(settings?.get('li').text()).toContain('Server')
    expect(settings?.get('li').text()).toContain('The address of the sync server.')
  })

  it('says the plugin contributes nothing where its manifest declares nothing', async () => {
    const wrapper = mountDetail({
      plugin: createManagedPlugin('sample.empty', 'Empty', { contributions: [] }),
    })
    await openTab(wrapper, 'Contributes')

    expect(wrapper.get('[role="tabpanel"]').text()).toBe('Contributes nothing.')
  })

  it('draws the failure card of a suspended plugin with its detail behind a toggle', async () => {
    const wrapper = mountDetail({ health: [health('start', 'error', 'exec error')] })
    const card = wrapper.getComponent(PluginNotice)

    expect(card.text()).toContain('The start does not work')
    expect(card.text()).not.toContain('exec error')
    expect(wrapper.findAllComponents(PluginNotice)).toHaveLength(1)

    const [retry, details] = card.findAll('button')
    await details?.trigger('click')
    expect(card.text()).toContain('exec error')
    expect(details?.attributes('aria-expanded')).toBe('true')
    await retry?.trigger('click')

    expect(wrapper.emitted('retry')).toHaveLength(1)
  })

  it('offers no details toggle for a failure without a detail', () => {
    const card = mountDetail({ health: [health('start', 'error')] }).getComponent(PluginNotice)

    expect(card.findAll('button').map((one) => one.text())).toStrictEqual(['Retry'])
  })

  it('draws the notice of the worst item and emits its fix', async () => {
    const wrapper = mountDetail({
      health: [health('quota', 'warning'), health('connection', 'error', 'No connection to ask.')],
    })
    const bar = wrapper.getComponent(PluginNotice)

    expect(bar.attributes('role')).toBe('alert')
    expect(bar.text()).toContain('The connection does not work')
    expect(bar.text()).not.toContain('The quota does not work')
    await bar.get('button').trigger('click')

    expect(wrapper.emitted('run-action')).toStrictEqual([['connection']])
  })

  it('draws the settings slot only where the application says it has settings', () => {
    expect(mountDetail({}, true).find('.settings-stub').exists()).toBe(false)
    expect(mountDetail({ hasSettings: true }, true).find('.settings-stub').exists()).toBe(true)
  })
})

describe('PluginDetail for a plugin that is not installed', () => {
  it('offers install where the application can install', async () => {
    const wrapper = mountDetail({
      plugin: createAvailablePlugin('sample.offer', 'Offered'),
      canInstall: true,
    })

    expect(wrapper.findComponent(Switch).exists()).toBe(false)
    expect(wrapper.text()).not.toContain('Enabled')
    await wrapper.getComponent(Button).trigger('click')

    expect(wrapper.emitted('install')).toHaveLength(1)
  })

  it('offers neither switch nor install where the application cannot install', () => {
    const wrapper = mountDetail({ plugin: createAvailablePlugin('sample.offer', 'Offered') })

    expect(wrapper.findComponent(Switch).exists()).toBe(false)
    expect(wrapper.findComponent(Button).exists()).toBe(false)
  })
})

describe('PluginData', () => {
  const mountData = (fileCount: number, problem = '') =>
    mount(PluginData, {
      props: { pluginId: 'sample.notes', pluginName: 'Notes', fileCount, problem },
    })

  it('offers no delete where the folder holds no files', () => {
    expect(mountData(0).find('button').exists()).toBe(false)
  })

  it('names the files and deletes only after the person confirms', async () => {
    const wrapper = mountData(3)
    expect(wrapper.text()).toContain('3 files in the plugin')

    await wrapper.get('button').trigger('click')
    expect(wrapper.get('[role="alert"]').text()).toContain('Delete 3 files of Notes?')
    expect(wrapper.emitted('delete-data')).toBeUndefined()

    await wrapper.findAll('[role="alert"] button')[0]?.trigger('click')

    expect(wrapper.emitted('delete-data')).toHaveLength(1)
    expect(wrapper.find('[role="alert"]').exists()).toBe(false)
  })

  it('keeps the data when the person keeps it', async () => {
    const wrapper = mountData(1)
    expect(wrapper.text()).toContain('1 file in the plugin')

    await wrapper.get('button').trigger('click')
    await wrapper.findAll('[role="alert"] button')[1]?.trigger('click')

    expect(wrapper.emitted('delete-data')).toBeUndefined()
    expect(wrapper.find('[role="alert"]').exists()).toBe(false)
  })

  it('shows why the data was not deleted', () => {
    expect(mountData(2, 'permission denied').get('[role="alert"]').text()).toBe('permission denied')
  })
})

describe('PluginDetail with a contributed tab', () => {
  const TabStub = defineComponent({
    props: { id: { type: String, required: true } },
    render() {
      return h('div', { class: 'view', 'data-tab': this.id }, 'vaults')
    },
  })
  const mountWithContributedTabs = (overrides: Partial<PluginDetailProps> = {}) =>
    mount(PluginDetail, {
      props: baseProps({
        hasSettings: true,
        contributedTabs: [{ id: 'sync', title: 'Sync' }],
        ...overrides,
      }),
      slots: { settings: SettingsStub, tab: (slot: { id: string }) => h(TabStub, { id: slot.id }) },
    })

  it('lists the tab right after Settings', () => {
    const tabs = mountWithContributedTabs().findAll('[role="tab"]')

    expect(tabs.map((one) => one.text())).toStrictEqual([
      'Settings',
      'Sync',
      'About',
      'Contributes',
      'Code audit',
    ])
  })

  it('draws the views of the tab with no card around them and not the settings', async () => {
    const wrapper = mountWithContributedTabs()
    await openTab(wrapper, 'Sync')

    const view = wrapper.get('.view')

    expect(view.attributes('data-tab')).toBe('sync')
    expect(view.element.closest('.settings-card')).toBeNull()
    expect(wrapper.find('.settings-stub').exists()).toBe(false)
  })

  it('moves through the tab with the arrow keys', async () => {
    const wrapper = mountWithContributedTabs()
    const selected = () => wrapper.get('[role="tab"][aria-selected="true"]').text()

    await wrapper.findAll('[role="tab"]')[0]?.trigger('keydown', { key: 'ArrowRight' })
    expect(selected()).toBe('Sync')
    await wrapper.findAll('[role="tab"]')[1]?.trigger('keydown', { key: 'ArrowRight' })
    expect(selected()).toBe('About')
  })

  it('ties the tab to its panel by id', async () => {
    const wrapper = mountWithContributedTabs()
    await openTab(wrapper, 'Sync')

    const panel = wrapper.get('[role="tabpanel"]')

    expect(getTab(wrapper, 'Sync')?.attributes('aria-controls')).toBe(panel.attributes('id'))
    expect(panel.attributes('aria-labelledby')).toBe(getTab(wrapper, 'Sync')?.attributes('id'))
  })
})
