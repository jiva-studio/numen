import { computed, ref, watch, type Ref, type WatchSource } from 'vue'
import { getChatMatches } from '@/features/agent-chat'
import type { Timer } from '@numen/mobile-ui'
import type { FileApi, SearchScope } from '@/entities/file'
import type { ActionFailure } from '@/shared/lib/actionFailure'
import { useTextSearch } from './useTextSearch'

/** The view searched, the files of the vault as they are listed, and the two ways to pick one: open it, or move the plex to it. */
interface SearchedItems {
  readonly view: Readonly<Ref<string>>
  readonly files: WatchSource<unknown>
  readonly open: (path: string) => void
  readonly focus: (path: string) => void
}

/**
 * The search over the bar: whether it is open, its query, which is cleared when it closes, and the excerpts from the files
 * whose text holds the query, asked again when the files of `items` change, as they are listed again on every change of
 * the vault. The chats are searched for chats alone. `openItem` and `focusItem` pick a file and close the search.
 */
export function useSearch(
  api: Pick<FileApi, 'findText' | 'findSources'>,
  items: SearchedItems,
  timer: Timer,
  onFailure: (failure: ActionFailure) => void,
) {
  const query = ref('')
  const isSearching = ref(false)
  const getWholeScope = (): SearchScope => {
    if (!api.findSources) return 'files'
    return items.view.value === 'chats' ? 'chats' : 'all'
  }
  const scope = ref<SearchScope>(getWholeScope())
  const scrollTop = ref(0)
  watch(
    [query, items.view],
    () => {
      scope.value = getWholeScope()
    },
    { flush: 'sync' },
  )
  watch([query, scope], () => {
    scrollTop.value = 0
  })
  watch(isSearching, (open) => {
    if (!open) {
      query.value = ''
      scope.value = getWholeScope()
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

  return { query, isSearching, scope, scrollTop, textSearch, askAgain, openItem, focusItem }
}
