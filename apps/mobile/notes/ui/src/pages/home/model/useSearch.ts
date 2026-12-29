import { computed, ref, watch, type WatchSource } from 'vue'
import { getChatMatches } from '@/features/agent-chat'
import type { Timer } from '@numen/mobile-ui'
import type { FileApi, SearchScope } from '@/entities/file'
import type { ActionFailure } from '@/shared/lib/actionFailure'
import { useTextSearch } from './useTextSearch'

/** The files of the vault as they are listed, and the two ways to pick one: open it, or move the plex to it. */
interface SearchedItems {
  readonly files: WatchSource<unknown>
  readonly open: (path: string) => void
  readonly focus: (path: string) => void
}

/**
 * The search over the bar: whether it is open, its query, which is cleared when it closes, and the excerpts from the files
 * whose text holds the query, asked again when the files of `items` change, as they are listed again on every change of
 * the vault. `openItem` and `focusItem` pick a file and close the search.
 */
export function useSearch(
  api: Pick<FileApi, 'findText' | 'findSources'>,
  items: SearchedItems,
  timer: Timer,
  onFailure: (failure: ActionFailure) => void,
) {
  const query = ref('')
  const isSearching = ref(false)
  const scope = ref<SearchScope>(api.findSources ? 'all' : 'files')
  const scrollTop = ref(0)
  watch(
    query,
    () => {
      if (api.findSources) scope.value = 'all'
    },
    { flush: 'sync' },
  )
  watch([query, scope], () => {
    scrollTop.value = 0
  })
  watch(isSearching, (open) => {
    if (!open) {
      query.value = ''
      scope.value = api.findSources ? 'all' : 'files'
    }
  })
  const { excerpts, collections, isPending, askAgain } = useTextSearch({
    search: api,
    scope,
    query,
    timer,
    onFailure,
  })
  watch(items.files, askAgain)
  const groups = computed(() =>
    api.findSources
      ? { scope: scope.value, chats: getChatMatches(collections.value), scrollTop: scrollTop.value }
      : undefined,
  )
  const textSearch = computed(() => ({
    hits: excerpts.value,
    groups: groups.value,
    isPending: isPending.value,
  }))

  function openItem(path: string): void {
    isSearching.value = false
    items.open(path)
  }

  function focusItem(path: string): void {
    isSearching.value = false
    items.focus(path)
  }

  return { query, isSearching, scope, scrollTop, textSearch, openItem, focusItem }
}
