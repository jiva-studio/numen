/**
 * The state of a History tab: the vault it shows, the filter, the pages of changes loaded so far,
 * and what each undo answered.
 */
import { computed, ref, shallowRef, type ComputedRef, type Ref } from 'vue'
import { runInBackground } from '@numen/ui'
import {
  type Disposable,
  type HistoryHost,
  type VaultSummary,
  type VaultsHost,
} from '@numen/plugin-sdk'
import {
  describeHistoryFailure,
  describeRestoreFailure,
  describeSetOutcome,
  groupChanges,
  listSourceChoices,
  parseSourceChoice,
  type TimeFormat,
} from '../lib/changes'
import { createChangePages, type HistoryPhase, type PageQuery } from './pages'
import type { HistoryItem, Choice } from '../types'
import { t } from '../lib/t'

/** How many changes one page holds. */
export const PAGE_SIZE = 100

/** The vaults the tab can show and the one it shows. */
interface VaultChoice {
  readonly choices: ComputedRef<readonly Choice[]>
  readonly selected: Readonly<Ref<string>>
  select(id: string): void
}

/** Which changes the table keeps: the source and the text the path contains. */
interface ChangeFilter {
  readonly choices: ComputedRef<readonly Choice[]>
  readonly source: Readonly<Ref<string>>
  readonly search: Readonly<Ref<string>>
  setSource(id: string): void
  setSearch(text: string): void
}

/** The changes loaded so far, newest first, and whether older ones follow. */
interface ChangeList {
  readonly phase: Readonly<Ref<HistoryPhase>>
  readonly failure: Readonly<Ref<string>>
  readonly items: ComputedRef<readonly HistoryItem[]>
  readonly hasMore: Readonly<Ref<boolean>>
  loadMore(): void
}

/** The undo of a change and of a change set, and what each answered, by the key of its item. */
interface ChangeUndo {
  readonly results: Readonly<Ref<ReadonlyMap<string, string>>>
  undoChange(id: number): void
  undoChangeSet(changeSet: string): void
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

function createUndo(
  history: HistoryHost | undefined,
  vaultId: Ref<string>,
  reload: () => Promise<void>,
  run: (task: Promise<void>) => void,
): ChangeUndo {
  const results = shallowRef<ReadonlyMap<string, string>>(new Map())
  const setResult = (key: string, text: string) => {
    results.value = new Map(results.value).set(key, text)
  }
  return {
    results,
    undoChange: (id) => {
      if (!history) return
      run(
        history.restoreChange(vaultId.value, id).then(async (answer) => {
          setResult(
            `change:${id}`,
            answer.ok ? t('undo.restored') : describeRestoreFailure(answer.error.error),
          )
          await reload()
        }),
      )
    },
    undoChangeSet: (changeSet) => {
      if (!history) return
      run(
        history.undoChangeSet(vaultId.value, changeSet).then(async (answer) => {
          setResult(
            `set:${changeSet}`,
            answer.ok
              ? describeSetOutcome(answer.value)
              : describeHistoryFailure(answer.error.error),
          )
          await reload()
        }),
      )
    },
  }
}

export function createHistoryView(deps: {
  readonly history: HistoryHost | undefined
  readonly vaults: Pick<VaultsHost, 'watch'> | undefined
  readonly format: TimeFormat
  readonly pageSize: number
}): HistoryController {
  const vaultList = shallowRef<readonly VaultSummary[]>([])
  const vaultId = ref('')
  const source = ref('all')
  const search = ref('')
  const pages = createChangePages(deps.vaults ? deps.history : undefined, deps.pageSize)
  const items = computed(() => groupChanges(pages.loaded.value, deps.format))
  const getQuery = (): PageQuery => ({
    vaultId: vaultId.value,
    path: search.value,
    ...parseSourceChoice(source.value),
  })
  const reload = () => pages.requests.load(getQuery(), true)
  const run = (task: Promise<void>) => runInBackground(task, pages.requests.fail)
  const undo = createUndo(deps.history, vaultId, reload, run)
  let watching: Disposable | undefined
  let received: Disposable | undefined

  const selectVault = (id: string) => {
    if (id === vaultId.value) return
    vaultId.value = id
    run(reload())
    received?.dispose()
    received = deps.history?.watchChanges(id, () => run(pages.requests.refresh(getQuery())))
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
          run(reload())
        },
        setSearch: (text) => {
          search.value = text
          run(reload())
        },
      },
      changes: {
        phase: pages.phase,
        failure: pages.failure,
        items,
        hasMore: pages.hasMore,
        loadMore: () => run(pages.requests.load(getQuery(), false)),
      },
      undo,
    },
    start: () => {
      watching = deps.vaults?.watch((state) => {
        vaultList.value = state.vaults
        if (!state.vaults.some((one) => one.id === vaultId.value)) {
          selectVault(state.current?.id ?? state.vaults[0]?.id ?? '')
        }
      })
    },
    stop: () => {
      watching?.dispose()
      watching = undefined
      received?.dispose()
      received = undefined
      pages.requests.cancel()
    },
  }
}
