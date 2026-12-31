import { describe, expect, it, vi } from 'vitest'
import {
  asFailure,
  asValue,
  ReportedError,
  type HistoryChange,
  type HistoryHost,
  type HistoryQuery,
  type VaultsState,
} from '@numen/plugin-sdk'
import { createHistoryView } from './history'
import { createDayClock } from './dayClock'
import { createChangePages } from './pages'
import { createHistoryTimeline } from './timeline'

const PAGE = 2

const RUN = '01JRUNTOMATO00000000000000'
const GARDEN = { id: 'garden', name: 'Garden' }
const KITCHEN = { id: 'kitchen', name: 'Kitchen' }

const change = (id: number, fields: Partial<HistoryChange> = {}): HistoryChange => ({
  id,
  time: Date.UTC(2026, 3, 14, 9, id),
  kind: 'write',
  path: `Garden/Bed ${id}.md`,
  pathBefore: '',
  caller: '',
  callerName: '',
  changeSet: '',
  revertsChangeSet: '',
  isReverted: false,
  ...fields,
})

const createHost = (first: readonly HistoryChange[]) => {
  let changes = first
  const queries: HistoryQuery[] = []
  const watched = new Map<string, () => void>()
  const receive = (more: readonly HistoryChange[]) => {
    changes = [...more, ...changes]
    for (const handler of watched.values()) handler()
  }
  const host: HistoryHost = {
    watchChanges: (vaultId, handler) => {
      watched.set(vaultId, handler)
      return {
        dispose: () => {
          watched.delete(vaultId)
        },
      }
    },
    listChanges: async (query) => {
      queries.push(query)
      const older = changes.filter((one) => query.before === 0 || one.id < (query.before ?? 0))
      return asValue(older.slice(0, query.limit))
    },
    restoreChange: vi.fn(async () => asFailure({ error: 'changedSince' as const, message: '' })),
    undoChangeSet: vi.fn(async () =>
      asValue({ undone: ['Garden/Bed 2.md'], kept: ['Garden/Bed 3.md'] }),
    ),
  }
  return { host, queries, receive, watched }
}

const createVaults = (state: VaultsState) => {
  let update: ((state: VaultsState) => void) | undefined
  return {
    watch: (handler: (state: VaultsState) => void) => {
      update = handler
      handler(state)
      return {
        dispose: () => {
          update = undefined
        },
      }
    },
    show: (next: VaultsState) => update?.(next),
  }
}

const settle = () => new Promise((resolve) => setTimeout(resolve, 0))

describe('the history clock', () => {
  it('keeps one midnight timer and releases it on stop', () => {
    vi.useFakeTimers()
    try {
      const clock = createDayClock()
      clock.start()
      clock.start()
      expect(vi.getTimerCount()).toBe(1)
      clock.stop()
      expect(vi.getTimerCount()).toBe(0)
    } finally {
      vi.useRealTimers()
    }
  })
})

describe('the history pages', () => {
  it('reads back to the last loaded change and retains the list on a failed refresh', async () => {
    const { host, queries } = createHost([change(5), change(4), change(3), change(2)])
    const listChanges = vi.fn<HistoryHost['listChanges']>().mockImplementation(host.listChanges)
    const pages = createChangePages({ ...host, listChanges }, PAGE)
    const query = { vaultId: 'garden', source: 'all' as const }
    await pages.requests.load(query, true)
    await pages.requests.load(query, false)
    await pages.requests.refresh(query)
    expect(queries.map((one) => one.before)).toStrictEqual([0, 4, 0, 4])

    listChanges.mockResolvedValueOnce(asFailure({ error: 'notFound', message: '' }))
    await pages.requests.refresh(query)
    expect(pages.failure.value).toBe('The vault is no longer in the list.')
    expect(pages.loaded.value.map((one) => one.id)).toStrictEqual([5, 4, 3, 2])
  })

  it('reports a rejected read and permits a later page request', async () => {
    const { host, queries } = createHost([change(1)])
    const listChanges = vi.fn<HistoryHost['listChanges']>().mockImplementation(host.listChanges)
    const pages = createChangePages({ ...host, listChanges }, PAGE)
    const query = { vaultId: 'garden', source: 'all' as const }
    await pages.requests.load(query, false)
    expect(queries[0]?.before).toBe(0)
    listChanges.mockRejectedValueOnce(new ReportedError('The history service stopped'))
    await pages.requests.load(query, true).catch(pages.requests.fail)
    expect(pages.failure.value).toBe('The history service stopped')
    expect(pages.isLoading.value).toBe(false)
    await pages.requests.load(query, false)
    expect(queries.map((one) => one.before)).toStrictEqual([0, 0, 1])
  })

  it('waits for a vault and tracks the first request until it finishes', async () => {
    const { host, queries } = createHost([change(1)])
    const pages = createChangePages(host, PAGE)
    const query = { vaultId: '', path: '', source: 'all' as const }
    expect(pages.isLoading.value).toBe(false)
    await pages.requests.load(query, true)
    await pages.requests.refresh(query)
    expect(queries).toStrictEqual([])

    const read = pages.requests.load({ ...query, vaultId: 'garden' }, true)
    expect(pages.isLoading.value).toBe(true)
    await read
    expect(pages.isLoading.value).toBe(false)
    expect(pages.loaded.value).toHaveLength(1)
  })

  it('keeps a newer query when a refresh of the previous list finishes last', async () => {
    const { host } = createHost([change(3), change(2)])
    const listChanges = vi.fn<HistoryHost['listChanges']>().mockImplementation(host.listChanges)
    const pages = createChangePages({ ...host, listChanges }, PAGE)
    const query = { vaultId: 'garden', path: '', source: 'all' as const }
    await pages.requests.load(query, true)
    let finish!: (changes: readonly HistoryChange[]) => void
    const pending = new Promise<readonly HistoryChange[]>((resolve) => {
      finish = resolve
    })
    listChanges.mockImplementationOnce(async () => asValue(await pending))
    const refresh = pages.requests.refresh(query)
    await pages.requests.load({ ...query, path: 'Bed' }, true)
    finish([change(5), change(4)])
    await refresh
    expect(pages.isLoading.value).toBe(false)
    expect(pages.loaded.value.map((one) => one.id)).toStrictEqual([3, 2])
  })

  it('does not apply a pending page after the tab closes', async () => {
    const { host } = createHost([change(1)])
    const pages = createChangePages(host, PAGE)
    const read = pages.requests.load({ vaultId: 'garden', source: 'all' }, true)
    pages.requests.cancel()
    await read
    expect(pages.loaded.value).toStrictEqual([])
  })
})

describe('the phone history', () => {
  it('watches the current vault once and changes the watch when the vault changes', async () => {
    const { host, watched, queries, receive } = createHost([change(1)])
    const vaults = createVaults({ vaults: [GARDEN, KITCHEN], current: null })
    const controller = createHistoryTimeline({
      history: host,
      vaults,
      openFile: vi.fn(),
      pageSize: PAGE,
    })
    controller.start()
    try {
      expect(controller.view.status.value).toBe('loading')
      expect(queries).toHaveLength(0)
      vaults.show({ vaults: [GARDEN, KITCHEN], current: GARDEN })
      expect(controller.view.status.value).toBe('loading')
      await settle()
      vaults.show({ vaults: [GARDEN, KITCHEN], current: GARDEN })
      expect(queries).toHaveLength(1)
      expect(queries[0]).toMatchObject({ vaultId: 'garden', source: 'all', path: '', before: 0 })
      vaults.show({ vaults: [GARDEN, KITCHEN], current: KITCHEN })
      await settle()
      expect([...watched.keys()]).toStrictEqual(['kitchen'])
      expect(controller.view.status.value).toBe('ready')
      receive([change(2)])
      await settle()
      expect(queries.at(-1)).toMatchObject({
        vaultId: 'kitchen',
        source: 'all',
        path: '',
        before: 0,
      })
      controller.view.place.toggleRun(RUN)
      controller.view.place.toggleRun(RUN)
      expect(controller.view.place.openRuns.value.size).toBe(0)
    } finally {
      controller.stop()
    }
    expect(watched.size).toBe(0)
  })

  it('reports an unavailable history and skips reads without a host', () => {
    const controller = createHistoryTimeline({
      history: undefined,
      vaults: createVaults({ vaults: [GARDEN], current: GARDEN }),
      openFile: vi.fn(),
      pageSize: PAGE,
    })
    controller.start()
    try {
      expect(controller.view.status.value).toBe('unavailable')
      controller.view.retry()
      controller.view.loadOlder()
      expect(controller.view.status.value).toBe('unavailable')
    } finally {
      controller.stop()
    }
  })
})

const open = async (
  host: HistoryHost,
  state: VaultsState = { vaults: [GARDEN], current: GARDEN },
) => {
  const controller = createHistoryView({
    history: host,
    vaults: createVaults(state),
    format: { locale: 'en-GB', timeZone: 'UTC' },
    pageSize: PAGE,
  })
  controller.start()
  await settle()
  return controller.view
}

describe('the History tab', () => {
  it('can close before the first vault appears or while its history is loading', async () => {
    const { host, queries } = createHost([change(1)])
    const vaults = createVaults({ vaults: [], current: null })
    const controller = createHistoryView({ history: host, vaults, format: {}, pageSize: PAGE })
    controller.stop()
    controller.start()
    expect(queries).toHaveLength(0)
    vaults.show({ vaults: [GARDEN], current: GARDEN })
    controller.stop()
    await settle()
    expect(controller.view.changes.items.value).toStrictEqual([])
  })

  it('starts empty and keeps the selected vault while it is available', async () => {
    const { host, queries, watched } = createHost([change(1)])
    const vaults = createVaults({ vaults: [GARDEN, KITCHEN], current: null })
    const controller = createHistoryView({ history: host, vaults, format: {}, pageSize: PAGE })
    const { view } = controller

    expect(view.vaults.choices.value).toStrictEqual([])
    expect(view.vaults.selected.value).toBe('')
    expect(view.filter.source.value).toBe('all')
    expect(view.filter.search.value).toBe('')
    expect(view.changes.phase.value).toBe('loading')
    expect(view.changes.items.value).toStrictEqual([])
    expect(view.changes.failure.value).toBe('')
    expect(view.changes.hasMore.value).toBe(false)

    controller.start()
    await settle()
    expect(view.vaults.choices.value).toStrictEqual([
      { id: 'garden', text: 'Garden' },
      { id: 'kitchen', text: 'Kitchen' },
    ])
    expect(view.vaults.selected.value).toBe('garden')
    expect(queries[0]).toMatchObject({ vaultId: 'garden', source: 'all', path: '' })
    vaults.show({ vaults: [GARDEN, KITCHEN], current: KITCHEN })
    view.vaults.select('garden')
    expect(queries).toHaveLength(1)
    expect(view.vaults.selected.value).toBe('garden')

    vaults.show({ vaults: [KITCHEN], current: KITCHEN })
    expect(view.vaults.selected.value).toBe('kitchen')
    expect([...watched.keys()]).toStrictEqual(['kitchen'])
    controller.stop()
    expect(watched.size).toBe(0)
  })

  it('keeps the results of the new vault when the old request finishes last', async () => {
    const { host } = createHost([])
    let finish!: (changes: readonly HistoryChange[]) => void
    const first = new Promise<readonly HistoryChange[]>((resolve) => {
      finish = resolve
    })
    const history: HistoryHost = {
      ...host,
      listChanges: async ({ vaultId }) =>
        asValue(vaultId === 'garden' ? await first : [change(2, { path: 'Kitchen/Pie.md' })]),
    }
    const view = await open(history, { vaults: [GARDEN, KITCHEN], current: GARDEN })
    view.vaults.select('kitchen')
    await settle()
    finish([change(3)])
    await settle()

    expect(view.changes.items.value.map((item) => item.key)).toStrictEqual(['change:2'])
    expect(view.changes.phase.value).toBe('ready')
  })

  it('shows the read failure and allows another query', async () => {
    const { host } = createHost([change(1)])
    const view = await open({
      ...host,
      listChanges: async (query) =>
        query.path === ''
          ? asFailure({ error: 'notFound' as const, message: '' })
          : host.listChanges(query),
    })

    expect(view.changes.phase.value).toBe('failed')
    expect(view.changes.failure.value).toBe('The vault is no longer in the list.')
    view.filter.setSearch('Bed')
    await settle()
    expect(view.changes.phase.value).toBe('ready')
    expect(view.changes.items.value.map((item) => item.key)).toStrictEqual(['change:1'])
  })

  it('reports a rejected read from the host', async () => {
    const { host } = createHost([])
    const view = await open({
      ...host,
      listChanges: async () => {
        throw new ReportedError('History service stopped')
      },
    })

    expect(view.changes.phase.value).toBe('failed')
    expect(view.changes.failure.value).toContain('History service stopped')
  })

  it('shows the changes received from another device, with as many as were loaded', async () => {
    const stored = [change(5), change(4), change(3), change(2), change(1)]
    const { host, receive } = createHost(stored)
    const view = await open(host)
    view.changes.loadMore()
    await settle()
    const loaded = view.changes.items.value.length

    receive([change(6)])
    await settle()

    expect(view.changes.items.value.map((one) => one.key)).toContain('change:6')
    expect(view.changes.items.value.length).toBeGreaterThanOrEqual(loaded)
    expect(view.changes.phase.value).toBe('ready')
  })

  it('lists the changes of the vault the window shows', async () => {
    const { host, queries } = createHost([change(3, { changeSet: RUN }), change(2)])

    const view = await open(host, { vaults: [GARDEN, KITCHEN], current: KITCHEN })

    expect(queries[0]?.vaultId).toBe('kitchen')
    expect(view.changes.items.value.map((item) => item.key)).toStrictEqual([
      `set:${RUN}`,
      'change:2',
    ])
    expect(view.changes.phase.value).toBe('ready')
  })

  it('loads older changes after a full page', async () => {
    const all = Array.from({ length: PAGE + 1 }, (_, at) => change(PAGE + 1 - at))
    const { host } = createHost(all)
    const view = await open(host)
    expect(view.changes.hasMore.value).toBe(true)

    view.changes.loadMore()
    await settle()

    expect(view.changes.items.value).toHaveLength(PAGE + 1)
    expect(view.changes.hasMore.value).toBe(false)
  })

  it('loads no older changes of the last query while a new one loads', async () => {
    const all = Array.from({ length: PAGE + 1 }, (_, at) => change(PAGE + 1 - at))
    const { host, queries } = createHost(all)
    const view = await open(host)

    view.filter.setSource('agent')
    expect(view.changes.hasMore.value).toBe(false)
    view.changes.loadMore()
    await settle()

    expect(queries.slice(1).map((query) => [query.source, query.before])).toStrictEqual([
      ['agent', 0],
    ])
  })

  it('asks for the source and the path the filter keeps', async () => {
    const { host, queries } = createHost([change(1)])
    const view = await open(host)

    view.filter.setSource('plugin:md.numen.importers.clip')
    view.filter.setSearch('tomato')
    await settle()

    expect(queries.at(-1)).toMatchObject({
      vaultId: 'garden',
      path: 'tomato',
      source: 'plugin',
      caller: 'md.numen.importers.clip',
    })
  })

  it('undoes one change and shows why the core refused it', async () => {
    const { host } = createHost([change(2), change(1)])
    const view = await open(host)

    view.undo.undoChange(1)
    await settle()

    expect(host.restoreChange).toHaveBeenCalledWith('garden', 1)
    expect(view.undo.results.value.get('change:1')).toBe(
      'Not undone: the file changed after this change. Undo the later change first.',
    )
  })

  it('undoes an agent run and shows the files undone and kept', async () => {
    const { host } = createHost([change(3, { changeSet: RUN }), change(2, { changeSet: RUN })])
    const view = await open(host)

    view.undo.undoChangeSet(RUN)
    await settle()

    expect(host.undoChangeSet).toHaveBeenCalledWith('garden', RUN)
    expect(view.undo.results.value.get(`set:${RUN}`)).toBe(
      'Undone: Garden/Bed 2.md. Kept, changed since: Garden/Bed 3.md',
    )
  })

  it('says the history is unavailable where the window lists no vaults', () => {
    const controller = createHistoryView({
      history: createHost([change(1)]).host,
      vaults: undefined,
      format: {},
      pageSize: PAGE,
    })
    controller.start()

    expect(controller.view.changes.phase.value).toBe('unavailable')
  })

  it('says the history is unavailable where the window offers none', async () => {
    const controller = createHistoryView({
      history: undefined,
      vaults: createVaults({ vaults: [GARDEN], current: GARDEN }),
      format: {},
      pageSize: PAGE,
    })
    controller.start()

    expect(controller.view.changes.phase.value).toBe('unavailable')
    controller.view.undo.undoChange(1)
    controller.view.undo.undoChangeSet(RUN)
    expect(controller.view.undo.results.value.size).toBe(0)
  })
})
