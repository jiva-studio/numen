import { describe, expect, it, vi } from 'vitest'
import {
  asFailure,
  asValue,
  type HistoryChange,
  type HistoryHost,
  type HistoryQuery,
  type VaultsState,
} from '@numen/plugin-sdk'
import { createHistoryView } from './history'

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

const createVaults = (state: VaultsState) => ({
  watch: (handler: (state: VaultsState) => void) => {
    handler(state)
    return { dispose: () => undefined }
  },
})

const settle = () => new Promise((resolve) => setTimeout(resolve, 0))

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
  })
})
