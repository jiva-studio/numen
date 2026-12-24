import { ref, watch, type WatchSource } from 'vue'
import type { Timer } from '@numen/mobile-ui'
import type { FileApi } from '@/entities/file'
import type { ActionFailure } from '@/shared/lib/actionFailure'
import { useTextSearch } from './useTextSearch'

/**
 * The search over the bar: whether it is open, its query, which is cleared when it closes, and the excerpts from the files
 * whose text holds the query, asked again when `vaultFiles` changes, as the files of the vault are listed again on every
 * change of the vault.
 */
export function useSearch(
  api: Pick<FileApi, 'findText'>,
  vaultFiles: WatchSource<unknown>,
  timer: Timer,
  onFailure: (failure: ActionFailure) => void,
) {
  const query = ref('')
  const isSearching = ref(false)
  watch(isSearching, (open) => {
    if (!open) query.value = ''
  })
  const { excerpts, isPending, askAgain } = useTextSearch({ search: api, query, timer, onFailure })
  watch(vaultFiles, askAgain)
  return { query, isSearching, textHits: excerpts, isPending }
}
