/**
 * What the plugins have on the home screen: the views they place beside the recent notes, the notes they ask to open,
 * and the tab of a kind of theirs as a page over the views. The tab is opened as its page is opened and outlives the
 * pages opened over it, so the page is drawn again as it was left, and it is closed once another page follows it.
 */
import { computed, markRaw, onBeforeUnmount, shallowRef, watch } from 'vue'
import { SLOT, type SlotView } from '@numen/plugin-sdk'
import { usePluginTab } from '@/features/plugin-tab'
import type { HomePage } from '../lib/home'
import type { HomeScreenProps } from '../ui/HomeScreen/HomeScreen.types'
import type { useNavigationStack } from './useNavigationStack'

type TabPage = Extract<HomePage, { kind: 'tab' }>

/** What a note a plugin asks for reaches. */
interface NoteRequests {
  readonly open: (path: string) => void
  readonly createNote: () => void
}

function useRecentActions(slots: HomeScreenProps['slots']) {
  const views = shallowRef<readonly SlotView[]>([])
  const watching = slots?.watchEntries(SLOT.recentNotesActions, (entries) => {
    views.value = entries.filter((one) => one.kind === 'view')
  })
  onBeforeUnmount(() => watching?.dispose())
  return views
}

function usePluginPage(props: HomeScreenProps, pages: ReturnType<typeof useNavigationStack>) {
  const opened = shallowRef<{ readonly page: TabPage; readonly depth: number } | null>(null)
  const page = computed(() => {
    if (opened.value) return opened.value.page
    return pages.shown.value?.kind === 'tab' ? pages.shown.value : null
  })
  const kind = computed(
    () => props.plugins.kinds.find((one) => one.kind === page.value?.tab) ?? null,
  )
  const { state } = usePluginTab(kind, () => (page.value ? '' : null), null, page)

  watch(
    () => props.requestedTab,
    (asked) => {
      if (!asked) return
      const next: TabPage = { kind: 'tab', tab: asked.tab }
      pages.stack.push(next)
      opened.value = { page: next, depth: pages.stack.depth.value }
    },
  )
  watch(pages.stack.depth, (depth) => {
    if (opened.value && depth < opened.value.depth) opened.value = null
  })

  return computed(() =>
    kind.value && state.value ? { pane: markRaw(kind.value.pane), state: state.value } : null,
  )
}

export function useHomePlugins(
  props: HomeScreenProps,
  pages: ReturnType<typeof useNavigationStack>,
  notes: NoteRequests,
) {
  watch(
    () => props.requested,
    (asked) => asked && ('path' in asked ? notes.open(asked.path) : notes.createNote()),
  )
  return {
    recentActions: useRecentActions(props.slots),
    page: usePluginPage(props, pages),
  }
}
