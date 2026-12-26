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
  watch([term, revision, () => props.archive], ([text, , archive], [previous, , searched], onCleanup) => {
    // A change of the chat list searches again and keeps the results until the new answer.
    if (text !== previous || archive !== searched) {
      error.value = ''
      hits.value = []
      pending.value = Boolean(text && archive)
    }
    if (!text || !archive) return
    const controller = new AbortController()
    const handle = browserTimer.start(() => {
      runInBackground(
        archive.search(text, controller.signal).then((result) => {
          if (controller.signal.aborted) return
          pending.value = false
          hits.value = result.ok ? result.value : []
          error.value = result.ok ? '' : result.error.message
        }),
        reportFailure,
      )
    }, 250)
    onCleanup(() => {
      controller.abort()
      browserTimer.stop(handle)
    })
  })

  const rows = computed(() => getHitRows(hits.value))
  return { query, term, rows, error, pending }
}
