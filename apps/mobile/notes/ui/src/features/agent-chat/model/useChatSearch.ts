import { computed, ref, shallowRef, watch } from 'vue'
import { browserTimer } from '@numen/mobile-ui'
import { reportFailure, runInBackground } from '@numen/ui'
import type { chathistory } from '@numen/plugin-sdk/contracts'
import { getHitRows, type ChatListRow } from '../lib/chatList'
import type { useChatArchive } from './useChatArchive'

export function useChatSearch(props: {
  readonly chats: readonly ChatListRow[]
  readonly archive?: ReturnType<typeof useChatArchive>
}) {
  const query = ref('')
  const hits = shallowRef<readonly chathistory.ChatHit[]>([])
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

  const rows = computed(() => {
    if (props.archive || !term.value) return getHitRows(hits.value, term.value)
    const text = term.value.toLowerCase()
    const titles = props.chats.filter((chat) => chat.title.toLowerCase().includes(text))
    return getHitRows(titles.map(({ id, title }) => ({ chatId: id, title, excerpt: '' })), term.value)
  })
  return { query, term, rows, error, pending }
}
