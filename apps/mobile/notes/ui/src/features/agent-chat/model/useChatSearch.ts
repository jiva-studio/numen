import { computed, ref, shallowRef, watch } from 'vue'
import { browserTimer } from '@numen/mobile-ui'
import { reportFailure, runInBackground } from '@numen/ui'
import { getHitRows, type ChatHit } from '../lib/chatList'
import type { useChatArchive } from './useChatArchive'

export function useChatSearch(props: {
  readonly archive?: ReturnType<typeof useChatArchive>
}) {
  const query = ref('')
  const hits = shallowRef<readonly ChatHit[]>([])
  const error = ref('')
  const pending = ref(false)
  const term = computed(() => query.value.trim())

  const revision = computed(() => props.archive?.catalogue.page.value?.revision)
  watch([term, revision, () => props.archive], ([text, , archive], _, onCleanup) => {
    error.value = ''
    hits.value = []
    pending.value = false
    if (!text || !archive) return
    pending.value = true
    let isCurrent = true
    const handle = browserTimer.start(() => {
      runInBackground(
        archive.search(text).then((result) => {
          if (!isCurrent) return
          pending.value = false
          if (result.ok) hits.value = result.value
          else error.value = result.error.message
        }),
        reportFailure,
      )
    }, 250)
    onCleanup(() => {
      isCurrent = false
      browserTimer.stop(handle)
    })
  })

  const rows = computed(() => getHitRows(hits.value))
  return { query, term, rows, error, pending }
}
