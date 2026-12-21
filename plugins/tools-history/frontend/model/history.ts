/**
 * The state of a History tab: the vault it shows, the filter, the pages of changes loaded so far,
 * and what each undo answered.
 */
import { computed, ref, shallowRef, type ComputedRef, type Ref } from 'vue'
import type {
  Disposable,
  HistoryChange,
  HistoryHost,
  HistoryQuery,
  VaultSummary,
  VaultsHost,
} from '@numen/plugin-sdk'
import {
  addPlugins,
  describeRestoreFailure,
  describeRunOutcome,
  groupChanges,
  listSourceChoices,
  parseSourceChoice,
  type TimeFormat,
} from '../lib/changes'
import type { HistoryItem, Choice } from '../types'
import { WORDS } from '../words'

/** How many changes one page holds. */
export const PAGE_SIZE = 100

type HistoryPhase = 'loading' | 'ready' | 'failed' | 'unavailable'

/** The vaults the tab can show and the one it shows. */
export interface VaultChoice {
  readonly choices: ComputedRef<readonly Choice[]>
  readonly selected: Readonly<Ref<string>>
  select(id: string): void
}

/** Which changes the table keeps: the source and the text the path contains. */
export interface ChangeFilter {
  readonly choices: ComputedRef<readonly Choice[]>
  readonly source: Readonly<Ref<string>>
  readonly search: Readonly<Ref<string>>
  setSource(id: string): void
  setSearch(text: string): void
}

/** The changes loaded so far, newest first, and whether older ones follow. */
export interface ChangeList {
  readonly phase: Readonly<Ref<HistoryPhase>>
  readonly failure: Readonly<Ref<string>>
  readonly items: ComputedRef<readonly HistoryItem[]>
  readonly hasMore: Readonly<Ref<boolean>>
  loadMore(): Promise<void>
}

/** The undo of a change and of an agent run, and what each answered, by the key of its item. */
export interface ChangeUndo {
  readonly results: Readonly<Ref<ReadonlyMap<string, string>>>
  undoChange(id: number): Promise<void>
  undoRun(run: string): Promise<void>
}

export interface HistoryView {
  readonly vaults: VaultChoice
  readonly filter: ChangeFilter
  readonly changes: ChangeList
  readonly undo: ChangeUndo
}

/** The tab state with the watch of the vaults it starts and stops. */
export interface HistoryController {
  readonly view: HistoryView
  start(): void
  stop(): void
}

/** Where the pages of changes are read from, and the vault and filter they are read for. */
type PageQuery = Omit<HistoryQuery, 'before' | 'limit'>

/** The pages of changes of one query, newest first, and the plugins they name. */
function createChangePages(history: HistoryHost | undefined, format: TimeFormat) {
  const loaded = shallowRef<readonly HistoryChange[]>([])
  const plugins = shallowRef<ReadonlyMap<string, string>>(new Map())
  const phase = ref<HistoryPhase>(history ? 'loading' : 'unavailable')
  const failure = ref('')
  const hasMore = ref(false)
  let request = 0

  const load = async (query: PageQuery, isReset: boolean): Promise<void> => {
    if (!history || query.vaultId === '') return
    const asked = ++request
    const before = isReset ? 0 : (loaded.value.at(-1)?.id ?? 0)
    const answer = await history.listChanges({ ...query, before, limit: PAGE_SIZE })
    if (asked !== request) return
    if (!answer.ok) {
      phase.value = 'failed'
      failure.value = answer.error.message
      return
    }
    loaded.value = isReset ? answer.value : [...loaded.value, ...answer.value]
    plugins.value = addPlugins(plugins.value, answer.value)
    hasMore.value = answer.value.length === PAGE_SIZE
    phase.value = 'ready'
  }

  return {
    phase,
    failure,
    items: computed(() => groupChanges(loaded.value, format)),
    hasMore,
    plugins,
    load,
    cancel: () => {
      request++
    },
  }
}

/** The undo of a change and of a run in the selected vault, and what each answered. */
function createUndo(history: HistoryHost | undefined, vaultId: Ref<string>, reload: () => Promise<void>): ChangeUndo {
  const results = shallowRef<ReadonlyMap<string, string>>(new Map())
  const setResult = (key: string, text: string) => {
    results.value = new Map(results.value).set(key, text)
  }
  return {
    results,
    undoChange: async (id) => {
      if (!history) return
      const answer = await history.restoreChange(vaultId.value, id)
      setResult(
        `change:${id}`,
        answer.ok ? WORDS.restored : describeRestoreFailure(answer.error.error),
      )
      await reload()
    },
    undoRun: async (run) => {
      if (!history) return
      const answer = await history.undoRun(vaultId.value, run)
      setResult(`run:${run}`, answer.ok ? describeRunOutcome(answer.value) : answer.error.message)
      await reload()
    },
  }
}

export function createHistoryView(deps: {
  readonly history: HistoryHost | undefined
  readonly vaults: Pick<VaultsHost, 'watch'>
  readonly format: TimeFormat
}): HistoryController {
  const vaultList = shallowRef<readonly VaultSummary[]>([])
  const vaultId = ref('')
  const source = ref('all')
  const search = ref('')
  const pages = createChangePages(deps.history, deps.format)
  const getQuery = (): PageQuery => ({
    vaultId: vaultId.value,
    path: search.value,
    ...parseSourceChoice(source.value),
  })
  const reload = () => pages.load(getQuery(), true)
  const undo = createUndo(deps.history, vaultId, reload)
  let watching: Disposable | undefined

  const selectVault = (id: string) => {
    if (id === vaultId.value) return
    vaultId.value = id
    void reload()
  }

  return {
    view: {
      vaults: {
        choices: computed(() => vaultList.value.map((one) => ({ id: one.id, text: one.name }))),
        selected: vaultId,
        select: selectVault,
      },
      filter: {
        choices: computed(() => listSourceChoices(pages.plugins.value)),
        source,
        search,
        setSource: (id) => {
          source.value = id
          void reload()
        },
        setSearch: (text) => {
          search.value = text
          void reload()
        },
      },
      changes: {
        phase: pages.phase,
        failure: pages.failure,
        items: pages.items,
        hasMore: pages.hasMore,
        loadMore: () => pages.load(getQuery(), false),
      },
      undo,
    },
    start: () => {
      watching = deps.vaults.watch((state) => {
        vaultList.value = state.vaults
        if (!state.vaults.some((one) => one.id === vaultId.value)) {
          selectVault(state.current?.id ?? state.vaults[0]?.id ?? '')
        }
      })
    },
    stop: () => {
      watching?.dispose()
      watching = undefined
      pages.cancel()
    },
  }
}
