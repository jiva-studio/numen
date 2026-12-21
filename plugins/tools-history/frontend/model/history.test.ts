import { describe, expect, it, vi } from 'vitest'
import {
  asFailure,
  asValue,
  type HistoryChange,
  type HistoryHost,
  type HistoryQuery,
  type VaultsState,
} from '@numen/plugin-sdk'
import { createHistoryView, PAGE_SIZE } from './history'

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
  run: '',
  ...fields,
})

const createHost = (changes: readonly HistoryChange[]) => {
  const queries: HistoryQuery[] = []
  const host: HistoryHost = {
    listChanges: async (query) => {
      queries.push(query)
      const older = changes.filter((one) => query.before === 0 || one.id < (query.before ?? 0))
      return asValue(older.slice(0, query.limit))
    },
    restoreChange: vi.fn(async () => asFailure({ error: 'changedSince' as const, message: '' })),
    undoRun: vi.fn(async () =>
      asValue({ undone: ['Garden/Bed 2.md'], kept: ['Garden/Bed 3.md'] }),
    ),
  }
  return { host, queries }
}

const createVaults = (state: VaultsState) => ({
  watch: (handler: (state: VaultsState) => void) => {
    handler(state)
    return { dispose: () => undefined }
  },
})

const settle = () => new Promise((resolve) => setTimeout(resolve, 0))

const open = async (host: HistoryHost, state: VaultsState = { vaults: [GARDEN], current: GARDEN }) => {
  const controller = createHistoryView({
    history: host,
    vaults: createVaults(state),
    format: { locale: 'en-GB', timeZone: 'UTC' },
  })
  controller.start()
  await settle()
  return controller.view
}

describe('the History tab', () => {
  it('lists the changes of the vault the window shows, the changes of a run under the run', async () => {
    const { host, queries } = createHost([change(3, { run: RUN }), change(2), change(1, { run: RUN })])

    const view = await open(host, { vaults: [GARDEN, KITCHEN], current: KITCHEN })

    expect(queries[0]?.vaultId).toBe('kitchen')
    expect(view.changes.items.value.map((item) => item.key)).toStrictEqual([`run:${RUN}`, 'change:2'])
    expect(view.changes.phase.value).toBe('ready')
  })

  it('loads older changes after a full page', async () => {
    const all = Array.from({ length: PAGE_SIZE + 3 }, (_, at) => change(PAGE_SIZE + 3 - at))
    const { host } = createHost(all)
    const view = await open(host)
    expect(view.changes.hasMore.value).toBe(true)

    await view.changes.loadMore()

    expect(view.changes.items.value).toHaveLength(PAGE_SIZE + 3)
    expect(view.changes.hasMore.value).toBe(false)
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

    await view.undo.undoChange(1)

    expect(host.restoreChange).toHaveBeenCalledWith('garden', 1)
    expect(view.undo.results.value.get('change:1')).toBe(
      'Not undone: the file changed after this change. Undo the later change first.',
    )
  })

  it('undoes an agent run and shows the files undone and kept', async () => {
    const { host } = createHost([change(3, { run: RUN }), change(2, { run: RUN })])
    const view = await open(host)

    await view.undo.undoRun(RUN)

    expect(host.undoRun).toHaveBeenCalledWith('garden', RUN)
    expect(view.undo.results.value.get(`run:${RUN}`)).toBe(
      'Undone: Garden/Bed 2.md. Kept, changed since: Garden/Bed 3.md',
    )
  })

  it('says the history is unavailable where the window offers none', async () => {
    const controller = createHistoryView({
      history: undefined,
      vaults: createVaults({ vaults: [GARDEN], current: GARDEN }),
      format: {},
    })
    controller.start()

    expect(controller.view.changes.phase.value).toBe('unavailable')
  })
})
