import { computed, ref, shallowRef, watch } from 'vue'
import { reportFailure, runInBackground } from '@numen/ui'
import { getHitRows, type ChatHit, type ChatSearch, type SearchMode } from '../lib/chatList'
import { WORDS } from '../words'

export function useChatSearch(search?: ChatSearch) {
  const query = ref('')
  const mode = ref<SearchMode>('both')
  const hits = shallowRef<readonly ChatHit[]>([])
  const error = ref('')
  const pending = ref(false)
  const term = computed(() => query.value.trim())

  watch([term, mode], ([text, kind], _, onCleanup) => {
    let isCurrent = true
    onCleanup(() => {
      isCurrent = false
    })
    error.value = ''
    hits.value = []
    pending.value = false
    if (!text) return
    if (!search) {
      error.value = WORDS.searchUnavailable
      return
    }
    pending.value = true
    runInBackground(
      search.search(text, kind).then((result) => {
        if (!isCurrent) return
        pending.value = false
        if (result.ok) hits.value = result.value
        else error.value = result.error
      }),
      reportFailure,
    )
  })

  return { query, mode, term, rows: computed(() => getHitRows(hits.value)), error, pending }
}
