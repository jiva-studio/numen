import { ref, watch } from 'vue'
import type { Timer } from '@numen/mobile-ui'
import type { FileApi } from '@/entities/file'
import { useTextSearch } from './useTextSearch'

/**
 * The search over the bar: whether it is open, its query, which is cleared when it closes, and the excerpts from the files
 * whose text holds the query, asked again by `askAgain` when the vault changes.
 */
export function useSearch(
  api: Pick<FileApi, 'findText'>,
  timer: Timer,
  onError: (text: string) => void,
) {
  const query = ref('')
  const isSearching = ref(false)
  watch(isSearching, (open) => {
    if (!open) query.value = ''
  })
  const { excerpts, isPending, askAgain } = useTextSearch({ search: api, query, timer, onError })
  return { query, isSearching, textHits: excerpts, isPending, askAgain }
}
