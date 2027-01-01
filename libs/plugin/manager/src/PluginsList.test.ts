import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import { IslandCard } from '@numen/ui'
import PluginsList from './PluginsList.vue'
import type { PluginHealth } from './pluginInfo'
import PluginRow from './PluginRow.vue'
import { createManagedPlugin, createAvailablePlugin } from './testing/managed'

const plugins = [
  createManagedPlugin(
    'sample.notes',
    'Notes',
    { readers: [{ id: 'markdown', extensions: ['md'] }] },
    {
      category: 'editors',
      feature: 'Markdown notes',
      tabKinds: ['note'],
    },
  ),
  createManagedPlugin('sample.tree', 'File Tree', {}, { category: 'views', feature: 'file tree' }),
  createManagedPlugin(
    'sample.agent',
    'Agent Chat',
    {},
    { category: 'views', feature: 'agent chat' },
  ),
  createAvailablePlugin('sample.offer', 'Offered Reader'),
]

const createHealth = (
  key: string,
  severity: PluginHealth['severity'],
  text: string,
): PluginHealth => ({ key, severity, text, detail: '', actionLabel: '' })

const PAGE_NAMES = [
  'System',
  'Appearance',
  'Editor',
  'Search',
  'Connections',
  'Identity and licenses',
]

const mountList = (props: Record<string, unknown> = {}) =>
  mount(PluginsList, { props: { plugins, enabled: {}, query: '', ...props } })

const listNames = (wrapper: ReturnType<typeof mountList>) =>
  wrapper.findAllComponents(PluginRow).map((row) => row.props('plugin').name)

describe('PluginsList', () => {
  it('offers keyboard shortcuts between Editor and Search when the window supports them', async () => {
    const wrapper = mountList({ hasShortcuts: true })
    const rows = wrapper.findAll('.navigation-row')
    expect(rows.map((one) => one.attributes('aria-label')).slice(2, 5)).toEqual([
      'Editor',
      'Keyboard shortcuts',
      'Search',
    ])
    await wrapper.get('button[aria-label="Keyboard shortcuts"]').trigger('click')
    expect(wrapper.emitted('select-plugin')).toStrictEqual([['shortcuts']])
  })

  it('marks the row "Identity and licenses" with each paid product and no other row', () => {
    const wrapper = mountList({ paidProducts: ['Numen Sync', 'Numen Voice'] })

    const rows = wrapper.findAll('.navigation-row')
    const marked = rows.filter((row) => row.find('.navigation-row__mark').exists())
    expect(marked.map((row) => row.get('.navigation-row__name').text())).toStrictEqual([
      'Identity and licenses',
    ])
    expect(marked[0]?.findAll('.navigation-row__mark').map((mark) => mark.text())).toStrictEqual([
      'Numen Sync',
      'Numen Voice',
    ])
  })

  it('draws no mark where there are no paid products', () => {
    const wrapper = mountList()

    expect(wrapper.find('.navigation-row__mark').exists()).toBe(false)
  })

  it('lists the plugins by the label of their category, then by name', () => {
    const wrapper = mountList()

    expect(listNames(wrapper)).toStrictEqual(['Notes', 'Agent Chat', 'File Tree', 'Offered Reader'])
  })

  it('shows the empty state when there are no plugins', () => {
    const wrapper = mountList({ plugins: [] })

    expect(wrapper.text()).toContain('No plugins installed.')
  })

  it('filters by what the query names and says when nothing matches', async () => {
    const wrapper = mountList()

    await wrapper.setProps({ query: 'agent' })
    expect(listNames(wrapper)).toStrictEqual(['Agent Chat'])

    await wrapper.setProps({ query: 'zzz' })
    expect(wrapper.text()).toContain('No plugins match “zzz”')
  })

  it('filters the plugins the enabled map switches off', async () => {
    const wrapper = mountList({ enabled: { 'sample.tree': false } })

    await wrapper.setProps({ query: '@disabled' })
    expect(listNames(wrapper)).toStrictEqual(['File Tree'])
  })

  it('passes the enabled state to each row, on unless the map says off', () => {
    const wrapper = mountList({ enabled: { 'sample.tree': false } })

    const states = Object.fromEntries(
      wrapper
        .findAllComponents(PluginRow)
        .map((row) => [row.props('plugin').id, row.props('isEnabled')]),
    )
    expect(states).toMatchObject({ 'sample.tree': false, 'sample.notes': true })
  })

  it('emits select-plugin with the id of the row, and the page of a row of the application', async () => {
    const wrapper = mountList()

    wrapper.findAllComponents(PluginRow)[0]?.vm.$emit('select-plugin')
    await wrapper.get('button[aria-label="System"]').trigger('click')
    await wrapper.get('button[aria-label="Connections"]').trigger('click')

    expect(wrapper.emitted('select-plugin')).toStrictEqual([
      ['sample.notes'],
      ['system'],
      ['connections'],
    ])
  })

  it('draws the six pages of the application as rows of one card titled Application, in order, each with its detail and no icon', () => {
    const wrapper = mountList()

    const card = wrapper.findAllComponents(IslandCard)[0]
    const rows = card?.findAll('button') ?? []
    expect(card?.get('header h3').text()).toBe('Application')
    expect(rows.map((one) => one.attributes('aria-label'))).toStrictEqual(PAGE_NAMES)
    expect(rows[3]?.text()).toContain('Reranking, limits and results')
    expect(rows[5]?.text()).toContain('Identity, this device and license keys')
    expect(rows.flatMap((one) => one.findAll('svg').length)).toStrictEqual(PAGE_NAMES.map(() => 1))
  })

  it('opens each page of the application with its own id', async () => {
    const wrapper = mountList()

    for (const name of PAGE_NAMES)
      await wrapper.get(`button[aria-label="${name}"]`).trigger('click')

    expect(wrapper.emitted('select-plugin')).toStrictEqual([
      ['system'],
      ['appearance'],
      ['editor'],
      ['search'],
      ['connections'],
      ['identity'],
    ])
  })

  it('draws the plugins in a card titled Plugins, rows with no icon but the chevron', () => {
    const wrapper = mountList()

    const card = wrapper.findAllComponents(IslandCard)[1]
    expect(card?.get('header h3').text()).toBe('Plugins')
    const rows = card?.findAll('button') ?? []
    expect(rows).toHaveLength(plugins.length)
    expect(rows.flatMap((one) => one.findAll('svg').length)).toStrictEqual(rows.map(() => 1))
  })

  it('hides the card of the pages while there is a query and brings it back when the query is cleared', async () => {
    const wrapper = mountList()
    expect(wrapper.findAllComponents(IslandCard)).toHaveLength(2)

    await wrapper.setProps({ query: 'agent' })
    expect(wrapper.findAllComponents(IslandCard)).toHaveLength(1)
    expect(wrapper.find('button[aria-label="System"]').exists()).toBe(false)
    expect(listNames(wrapper)).toStrictEqual(['Agent Chat'])

    await wrapper.setProps({ query: '' })
    expect(wrapper.findAllComponents(IslandCard)).toHaveLength(2)
    expect(wrapper.find('button[aria-label="System"]').exists()).toBe(true)
  })

  it('shows no pages and no Plugins card while the query matches no plugin, only the empty block', () => {
    const wrapper = mountList({ query: 'zzz' })

    expect(wrapper.find('button[aria-label="System"]').exists()).toBe(false)
    expect(wrapper.findAllComponents(IslandCard)).toHaveLength(0)
    expect(wrapper.text()).toContain('No plugins match “zzz”')
  })

  it('keeps the card of the pages when there are no plugins', () => {
    const wrapper = mountList({ plugins: [] })

    expect(wrapper.find('button[aria-label="System"]').exists()).toBe(true)
    expect(wrapper.text()).not.toContain('Plugins')
  })

  it('draws a stopped plugin as a button named for it and described by the reason', async () => {
    const start = createHealth('start', 'error', 'Model missing')
    const wrapper = mountList({ health: { 'sample.tree': [start] } })

    const card = wrapper.get('button.plugins-list__alarm[aria-label="File Tree"]')
    const reason = wrapper.get(`#${card.attributes('aria-describedby')}`)
    expect(reason.text()).toBe('Model missing')
    await card.trigger('click')

    expect(wrapper.emitted('select-plugin')).toStrictEqual([['sample.tree']])
  })

  it('draws a warning of a plugin as a card too, marked as a warning', () => {
    const quota = createHealth('quota', 'warning', 'Half used')
    const wrapper = mountList({ health: { 'sample.tree': [quota] } })

    const card = wrapper.get('button.plugins-list__alarm[aria-label="File Tree"]')
    expect(card.classes()).toContain('plugins-list__alarm--warning')
    expect(wrapper.get(`#${card.attributes('aria-describedby')}`).text()).toBe('Half used')
  })

  it('emits toggle-enabled with the id and the new state', () => {
    const wrapper = mountList()

    wrapper.findAllComponents(PluginRow)[1]?.vm.$emit('toggle-enabled', false)

    expect(wrapper.emitted('toggle-enabled')).toStrictEqual([['sample.agent', false]])
  })
})
