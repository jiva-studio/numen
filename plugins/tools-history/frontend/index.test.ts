import { effectScope } from 'vue'
import { flushPromises, mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import { asFailure, asValue, type HistoryChange, type HistoryHost } from '@numen/plugin-sdk'
import { createMockHostServices, createMockPluginContext } from '@numen/plugin-sdk/testing'
import { activate, HISTORY_KIND, OPEN_HISTORY_COMMAND } from './index'
import type { HistoryView } from './model/history'
import HistoryTab from './ui/HistoryTab.vue'

const RUN = '01JRUNTOMATO00000000000000'
const GARDEN = { id: 'garden', name: 'Garden' }

const change = (id: number, fields: Partial<HistoryChange>): HistoryChange => ({
  id,
  time: Date.UTC(2026, 3, 14, 9, id),
  kind: 'write',
  path: 'Garden/Tomatoes.md',
  pathBefore: '',
  caller: '',
  callerName: '',
  changeSet: '',
  revertsChangeSet: '',
  isReverted: false,
  ...fields,
})

const CHANGES: readonly HistoryChange[] = [
  change(4, {
    caller: 'md.numen.importers.clip',
    callerName: 'Web clipper',
    kind: 'create',
    path: 'Clips/Compost.md',
  }),
  change(3, {
    caller: 'md.numen.agents.tools.vault',
    callerName: 'Vault tools',
    changeSet: RUN,
    path: 'Garden/Peppers.md',
  }),
  change(2, {}),
  change(1, {
    caller: 'md.numen.agents.tools.vault',
    callerName: 'Vault tools',
    changeSet: RUN,
    kind: 'create',
    path: 'Garden/Basil.md',
  }),
]

const createHistory = (): HistoryHost => ({
  listChanges: async () => asValue(CHANGES),
  watchChanges: () => ({ dispose: () => undefined }),
  restoreChange: vi.fn(async () => asFailure({ error: 'contentNotKept' as const, message: '' })),
  undoChangeSet: vi.fn(async () =>
    asValue({ undone: ['Garden/Basil.md'], kept: ['Garden/Peppers.md'] }),
  ),
})

const openTab = async (history: HistoryHost) => {
  const plugin = createMockPluginContext({ pluginId: 'md.numen.tools.history' })
  const host = createMockHostServices({ history })
  host.vault.vaults.setState({ vaults: [GARDEN], current: GARDEN })
  activate(plugin, host)
  const kind = plugin.getRegisteredTabKinds()[0]
  const scope = effectScope()
  const state = scope.run(() => kind?.open?.('', 'tab-1')) as HistoryView
  const wrapper = mount(HistoryTab, { props: { state } })
  await flushPromises()
  return wrapper
}

describe('the History plugin', () => {
  it('registers the history tab kind and opens it on the history.open command', async () => {
    const opened: string[] = []
    const plugin = createMockPluginContext({ pluginId: 'md.numen.tools.history' })
    const host = createMockHostServices({
      openTab: (kind) => {
        opened.push(kind)
        return Promise.resolve(`tab:${kind}`)
      },
    })

    activate(plugin, host)

    expect(plugin.getRegisteredTabKinds().map((one) => one.kind)).toStrictEqual([HISTORY_KIND])
    await plugin.triggerCommand(OPEN_HISTORY_COMMAND)
    expect(opened).toStrictEqual([HISTORY_KIND])
  })

  it('shows each change with its file, action and source, the changes of a run under the run', async () => {
    const wrapper = await openTab(createHistory())

    const rows = wrapper
      .findAll('tbody tr')
      .map((row) => row.findAll('td').map((cell) => cell.text()))

    expect(rows.map((cells) => cells.slice(1, 4))).toStrictEqual([
      ['Clips/Compost.md', 'Created', 'Web clipper'],
      ['Agent run, 2 changes', 'Undo run'],
      ['Garden/Peppers.md', 'Edited', 'Agent'],
      ['Garden/Basil.md', 'Created', 'Agent'],
      ['Garden/Tomatoes.md', 'Edited', 'You'],
    ])
  })

  it('undoes an agent run and shows the files undone and kept', async () => {
    const history = createHistory()
    const wrapper = await openTab(history)

    await wrapper
      .findAll('button')
      .find((one) => one.text() === 'Undo run')
      ?.trigger('click')
    await flushPromises()

    expect(history.undoChangeSet).toHaveBeenCalledWith('garden', RUN)
    expect(wrapper.find('.history-set [role="status"]').text()).toBe(
      'Undone: Garden/Basil.md. Kept, changed since: Garden/Peppers.md',
    )
  })

  it('undoes one change and shows why it was refused', async () => {
    const history = createHistory()
    const wrapper = await openTab(history)
    const tomatoes = wrapper
      .findAll('tbody tr')
      .find((row) => row.text().includes('Garden/Tomatoes.md'))

    await tomatoes
      ?.findAll('button')
      .find((one) => one.text() === 'Undo')
      ?.trigger('click')
    await flushPromises()

    expect(history.restoreChange).toHaveBeenCalledWith('garden', 2)
    expect(
      wrapper
        .findAll('tbody tr')
        .find((row) => row.text().includes('Garden/Tomatoes.md'))
        ?.find('[role="status"]')
        .text(),
    ).toBe('Not undone: the content before this change was not kept.')
  })

  it('offers no undo of a run that was undone', async () => {
    const history = createHistory()
    const listChanges = async () =>
      asValue(CHANGES.map((one) => ({ ...one, isReverted: one.changeSet === RUN })))
    const wrapper = await openTab({ ...history, listChanges })

    expect(wrapper.find('.history-set').exists()).toBe(true)
    expect(wrapper.find('.history-set button').exists()).toBe(false)
  })

  it('shows an undo as a change set of the person that can be undone', async () => {
    const history = createHistory()
    const listChanges = async () =>
      asValue(
        CHANGES.map((one) => ({ ...one, revertsChangeSet: one.changeSet === RUN ? 'x' : '' })),
      )
    const wrapper = await openTab({ ...history, listChanges })

    const row = wrapper.find('.history-set')
    expect(row.text()).toContain('Undo, 2 changes')
    await row.find('button').trigger('click')

    expect(history.undoChangeSet).toHaveBeenCalledWith('garden', RUN)
    expect(wrapper.text()).not.toContain('Agent')
  })
})
