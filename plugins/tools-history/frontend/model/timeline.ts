/**
 * The state of the History tab of the phone: the changes of the vault in view grouped by day, the
 * runs opened and the scroll position, which outlive the page.
 */
import { computed, ref, shallowRef, type ComputedRef, type Ref } from 'vue'
import { getDateLocale, runInBackground } from '@numen/ui'
import type { Disposable, HistoryHost, VaultsHost } from '@numen/plugin-sdk'
import { groupByDay, type HistoryDay } from '../lib/days'
import { formatDay } from '../lib/dayText'
import { createDayClock } from './dayClock'
import { createChangePages } from './pages'

/** A day of the list with the name it is shown under. */
export interface NamedDay extends HistoryDay {
  readonly name: string
}

export type TimelineStatus = 'loading' | 'failed' | 'unavailable' | 'empty' | 'ready'

/** Where the person is in the list: the scroll position in pixels and the runs opened, by key. */
interface TimelinePlace {
  readonly scrollTop: Readonly<Ref<number>>
  scrollTo(top: number): void
  readonly openRuns: Readonly<Ref<ReadonlySet<string>>>
  toggleRun(key: string): void
}

export interface HistoryTimeline {
  readonly days: ComputedRef<readonly NamedDay[]>
  readonly status: ComputedRef<TimelineStatus>
  readonly failure: Readonly<Ref<string>>
  readonly hasMore: Readonly<Ref<boolean>>
  readonly place: TimelinePlace
  loadOlder(): void
  retry(): void
  openFile(path: string): void
}

/** The tab state with the watch of the vaults it starts and stops. */
export interface HistoryTimelineController {
  readonly view: HistoryTimeline
  start(): void
  stop(): void
}

function createPlace(): TimelinePlace {
  const openRuns = shallowRef<ReadonlySet<string>>(new Set())
  const scrollTop = ref(0)
  return {
    scrollTop,
    scrollTo: (top) => {
      scrollTop.value = top
    },
    openRuns,
    toggleRun: (key) => {
      const next = new Set(openRuns.value)
      if (!next.delete(key)) next.add(key)
      openRuns.value = next
    },
  }
}

export function createHistoryTimeline(deps: {
  readonly history: HistoryHost | undefined
  readonly vaults: Pick<VaultsHost, 'watch'> | undefined
  readonly openFile: (path: string) => void
  readonly pageSize: number
}): HistoryTimelineController {
  const pages = createChangePages(deps.vaults ? deps.history : undefined, deps.pageSize)
  const clock = createDayClock()
  let vaultId = ''
  let watching: Disposable | undefined
  let received: Disposable | undefined

  const load = (isReset: boolean) =>
    runInBackground(
      pages.requests.load({ vaultId, path: '', source: 'all' }, isReset),
      pages.requests.fail,
    )
  const refresh = () =>
    runInBackground(
      pages.requests.refresh({ vaultId, path: '', source: 'all' }),
      pages.requests.fail,
    )
  const watchReceived = () => {
    received?.dispose()
    received = deps.history?.watchChanges(vaultId, refresh)
  }
  const status = computed<TimelineStatus>(() => {
    if (pages.phase.value === 'unavailable') return 'unavailable'
    if (pages.isLoading.value || pages.phase.value === 'loading') return 'loading'
    if (pages.phase.value === 'failed') return 'failed'
    return pages.loaded.value.length === 0 ? 'empty' : 'ready'
  })

  return {
    view: {
      days: computed(() =>
        groupByDay(pages.loaded.value).map((day) => ({
          ...day,
          name: formatDay(day.start, clock.now.value, getDateLocale()),
        })),
      ),
      status,
      failure: pages.failure,
      hasMore: pages.hasMore,
      place: createPlace(),
      loadOlder: () => {
        if (status.value === 'ready' && pages.hasMore.value) load(false)
      },
      // A list that is there lacks the newest changes after a failed refresh, so it is listed again.
      retry: () => (pages.loaded.value.length === 0 ? load(true) : refresh()),
      openFile: deps.openFile,
    },
    start: () => {
      clock.start()
      watching = deps.vaults?.watch(({ current }) => {
        if (!current || current.id === vaultId) return
        vaultId = current.id
        load(true)
        watchReceived()
      })
    },
    stop: () => {
      clock.stop()
      watching?.dispose()
      watching = undefined
      received?.dispose()
      received = undefined
      pages.requests.cancel()
    },
  }
}
