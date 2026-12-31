import { effectScope } from 'vue'
import { flushPromises, mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import {
  asFailure,
  asValue,
  type HistoryChange,
  type HistoryHost,
  type HistoryQuery,
  type WorkspaceHost,
} from '@numen/plugin-sdk'
import { createMockHostServices, createMockPluginContext } from '@numen/plugin-sdk/testing'
import { activate, HISTORY_KIND, MORE_VIEW } from './index'
import type { HistoryTimeline } from './model/timeline'
import PhoneHistory from './ui/PhoneHistory.vue'

const GARDEN = { id: 'garden', name: 'Garden' }

const change = (id: number, fields: Partial<HistoryChange> = {}): HistoryChange => ({
  id,
  time: new Date(2026, 3, 14, 12, 0).getTime(),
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

const createHistory = (listChanges: HistoryHost['listChanges']): HistoryHost => ({
  listChanges,
  watchChanges: () => ({ dispose: () => undefined }),
  restoreChange: async () => asValue(undefined),
  undoChangeSet: async () => asValue({ undone: [], kept: [] }),
})

const openPage = async (history: HistoryHost, opened: string[] = []) => {
  const plugin = createMockPluginContext({
    pluginId: 'md.numen.tools.history',
    target: 'mobile.notes',
  })
  const workspace = { files: { open: (path: string) => opened.push(path) } }
  const host = createMockHostServices({
    history,
    workspace: workspace as unknown as WorkspaceHost,
  })
  host.vault.vaults.setState({ vaults: [GARDEN], current: GARDEN })
  activate(plugin, host)
  const kind = plugin.getRegisteredTabKinds()[0]
  const state = effectScope().run(() => kind?.open?.('', 'tab-1')) as HistoryTimeline
  const wrapper = mount(PhoneHistory, { props: { state } })
  await (vi.isFakeTimers() ? vi.advanceTimersByTimeAsync(0) : flushPromises())
  return { wrapper, state }
}

const serve = (changes: readonly HistoryChange[]) => createHistory(async () => asValue(changes))

describe('the History plugin on the phone', () => {
  it('shows the button of the recent notes, which opens the history', async () => {
    const opened: string[] = []
    const plugin = createMockPluginContext({
      pluginId: 'md.numen.tools.history',
      target: 'mobile.notes',
    })
    const host = createMockHostServices({
      openTab: (kind) => {
        opened.push(kind)
        return Promise.resolve(kind)
      },
    })

    activate(plugin, host)
    const [view] = plugin.getRegisteredSlotViews()
    await mount(view?.component as never)
      .find('button')
      .trigger('click')

    expect(view?.id).toBe(MORE_VIEW)
    expect(opened).toStrictEqual([HISTORY_KIND])
  })

  it('says that there are no changes in an empty history', async () => {
    const { wrapper } = await openPage(serve([]))

    expect(wrapper.text()).toContain('No changes yet')
  })

  it('says that the history was not read and reads it again on request', async () => {
    const listChanges = vi
      .fn<HistoryHost['listChanges']>()
      .mockResolvedValueOnce(asFailure({ error: 'notFound', message: '' }))
      .mockResolvedValue(asValue([change(1)]))
    const { wrapper } = await openPage(createHistory(listChanges))
    expect(wrapper.text()).toContain('History not read')

    await wrapper.find('button').trigger('click')
    await flushPromises()

    expect(wrapper.text()).toContain('Tomatoes')
  })

  it('shows the received changes after a retry of the read that failed', async () => {
    let receive: () => void = vi.fn()
    const listChanges = vi
      .fn<HistoryHost['listChanges']>()
      .mockResolvedValueOnce(asValue([change(1)]))
      .mockResolvedValueOnce(asFailure({ error: 'notFound', message: '' }))
      .mockResolvedValue(asValue([change(2, { path: 'Garden/Peppers.md' }), change(1)]))
    const { wrapper } = await openPage({
      ...createHistory(listChanges),
      watchChanges: (_vaultId, handler) => {
        receive = handler
        return { dispose: () => undefined }
      },
    })
    receive()
    await flushPromises()

    expect(wrapper.text()).toContain('History not read')
    const retry = wrapper.findAll('button').find((one) => one.text() === 'Try again')
    await retry!.trigger('click')
    await flushPromises()

    expect(wrapper.text()).toContain('Peppers')
  })

  it('shows consecutive edits of one file as one row', async () => {
    const { wrapper } = await openPage(serve([change(2), change(1, { kind: 'create' })]))

    const rows = wrapper.findAll('[data-testid="history-row"]')
    expect(rows).toHaveLength(1)
    expect(rows[0]?.text()).toContain('Created')
  })

  it('shows the time of a change at the end of its row, and of an agent run once, on the run', async () => {
    const { wrapper } = await openPage(
      serve([change(2), change(1, { changeSet: 'run', path: 'Garden/Basil.md' })]),
    )

    const [single, inRun] = wrapper.findAll('[data-testid="history-row"]')
    expect(single?.text()).toContain(' · 12:00')
    expect(inRun?.text()).not.toContain('12:00')
    expect(wrapper.get('[data-testid="history-run"]').text()).toContain('12:00')
  })

  it('shows an agent run that crosses midnight as a row in both days', async () => {
    const run = { changeSet: 'run', caller: 'org.example.agent' }
    const { wrapper } = await openPage(
      serve([
        change(2, { ...run, time: new Date(2026, 3, 14, 0, 1).getTime() }),
        change(1, { ...run, time: new Date(2026, 3, 13, 23, 59).getTime() }),
      ]),
    )

    expect(wrapper.findAll('section')).toHaveLength(2)
    expect(wrapper.findAll('[data-testid="history-run"]')).toHaveLength(2)
  })

  it('names the days again after midnight', async () => {
    vi.useFakeTimers({ now: new Date(2026, 3, 14, 23, 59) })
    const { wrapper } = await openPage(serve([change(1)]))
    expect(wrapper.find('h2').text()).toBe('Today')

    await vi.advanceTimersByTimeAsync(2 * 60_000)

    expect(wrapper.find('h2').text()).toBe('Yesterday')
    vi.useRealTimers()
  })

  it('opens the note of a row, and not of a deleted file', async () => {
    const opened: string[] = []
    const { wrapper } = await openPage(
      serve([
        change(2),
        change(1, { kind: 'remove', path: '.trash/Old.md', pathBefore: 'Garden/Old.md' }),
      ]),
      opened,
    )

    for (const row of wrapper.findAll('[data-testid="history-row"]')) await row.trigger('click')

    expect(opened).toStrictEqual(['Garden/Tomatoes.md'])
  })

  it('keeps the runs opened when the page is drawn again', async () => {
    const { wrapper, state } = await openPage(serve([change(1, { changeSet: 'run' })]))
    await wrapper.find('[data-testid="history-run"]').trigger('click')
    wrapper.unmount()

    const again = mount(PhoneHistory, { props: { state } })

    expect(again.find('[data-testid="history-run"]').attributes('aria-expanded')).toBe('true')
  })

  it('loads older changes without a scroll while the page is not filled', async () => {
    const pages = vi.fn(async ({ before }: HistoryQuery) =>
      asValue(
        before
          ? [change(1, { path: 'Garden/Basil.md' })]
          : Array.from({ length: 100 }, (_, at) => change(101 - at)),
      ),
    )

    const { wrapper } = await openPage(createHistory(pages))
    await flushPromises()

    expect(pages).toHaveBeenCalledTimes(2)
    expect(wrapper.text()).toContain('Basil')
  })

  it('loads the next page when the scroll reaches half a screen from the end', async () => {
    const listChanges = vi
      .fn<HistoryHost['listChanges']>()
      .mockResolvedValueOnce(asValue([change(101)]))
      .mockResolvedValueOnce(asValue(Array.from({ length: 100 }, (_, at) => change(101 - at))))
      .mockResolvedValue(asValue([change(1, { path: 'Garden/Basil.md' })]))
    const { wrapper, state } = await openPage(createHistory(listChanges))
    const page = wrapper.get<HTMLElement>('[data-testid="history-page"]')
    Object.defineProperty(page.element, 'scrollHeight', { value: 900 })
    Object.defineProperty(page.element, 'clientHeight', { value: 300 })

    page.element.scrollTop = 449
    await page.trigger('scroll')
    expect(state.place.scrollTop.value).toBe(449)
    state.retry()
    await flushPromises()
    expect(listChanges).toHaveBeenCalledTimes(2)
    page.element.scrollTop = 450
    await page.trigger('scroll')
    await flushPromises()
    expect(listChanges).toHaveBeenCalledTimes(3)
    expect(wrapper.text()).toContain('Basil')
    expect(state.place.scrollTop.value).toBe(450)
    wrapper.unmount()
    const again = mount(PhoneHistory, { props: { state } })
    expect(again.get<HTMLElement>('[data-testid="history-page"]').element.scrollTop).toBe(450)
    again.unmount()
  })

  it('keeps the first visible row in place when another device adds a row above it', async () => {
    let receive: () => void = vi.fn()
    const listChanges = vi
      .fn<HistoryHost['listChanges']>()
      .mockResolvedValueOnce(asValue([change(1)]))
      .mockResolvedValue(asValue([change(2, { path: 'Garden/Basil.md' }), change(1)]))
    const { wrapper } = await openPage({
      ...createHistory(listChanges),
      watchChanges: (_vaultId, handler) => {
        receive = handler
        return { dispose: () => undefined }
      },
    })
    const page = wrapper.get<HTMLElement>('[data-testid="history-page"]').element
    const row = wrapper.get('[data-anchor="change:1"]').element
    page.scrollTop = 40
    vi.spyOn(page, 'getBoundingClientRect').mockReturnValue(new DOMRect(0, 10, 320, 300))
    vi.spyOn(row, 'getBoundingClientRect').mockImplementation(
      () => new DOMRect(0, wrapper.text().includes('Basil') ? 80 : 20, 320, 60),
    )

    receive()
    await flushPromises()

    expect(wrapper.text()).toContain('Basil')
    expect(page.scrollTop).toBe(100)
    wrapper.unmount()
  })
})
