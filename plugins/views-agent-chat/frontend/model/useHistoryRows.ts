import { computed, ref, shallowRef, watch } from 'vue'
import type { chathistory } from '@numen/plugin-sdk/contracts'
import type { ChatTarget } from '../types'
import type { useAgentHistory } from './useAgentHistory'

type History = ReturnType<typeof useAgentHistory>
const date = new Intl.DateTimeFormat('en-GB', {
  day: 'numeric',
  month: 'short',
})
const dated = new Intl.DateTimeFormat('en-GB', {
  day: 'numeric',
  month: 'short',
  year: 'numeric',
})
const time = new Intl.DateTimeFormat('en-GB', {
  hour: '2-digit',
  minute: '2-digit',
  hourCycle: 'h23',
})

function formatChatDate(instant: string) {
  const message = new Date(instant)
  const calendar = message.getFullYear() === new Date().getFullYear() ? date : dated
  return calendar.format(message) + ' · ' + time.format(message)
}

function getExcerpt(text: string, query: string) {
  const start = text.toLowerCase().indexOf(query.toLowerCase())
  if (start < 0) return { before: text, match: '', after: '' }
  const end = start + query.length
  return {
    before: text.slice(0, start),
    match: text.slice(start, end),
    after: text.slice(end),
  }
}

export function useHistoryRows(history: History) {
  const query = ref('')
  const term = computed(() => query.value.trim())
  const hits = shallowRef<readonly chathistory.ChatHit[]>([])
  const isPending = ref(false)
  const error = ref('')
  const { catalogue } = history
  const items = computed(() => {
    if (term.value) {
      return hits.value.map((hit) => ({
        target: hit,
        title: getExcerpt(hit.title, term.value),
        excerpt: getExcerpt(hit.excerpt, term.value),
        date: '',
      }))
    }
    return catalogue.rows.value.map((chat) => ({
      target: getChatTarget(chat),
      title: { before: chat.title, match: '', after: '' },
      date: formatChatDate(chat.lastMessageAt),
      excerpt: undefined,
    }))
  })

  watch([term, catalogue.rows], ([text], _, onCleanup) => {
    hits.value = []
    error.value = ''
    isPending.value = !!text
    if (!text) return
    let isCurrent = true
    const timer = setTimeout(async () => {
      const result = await history.search(text)
      if (!isCurrent) return
      isPending.value = false
      if (result.ok) hits.value = result.value
      else error.value = result.error.message
    }, 250)
    onCleanup(() => {
      clearTimeout(timer)
      isCurrent = false
    })
  })

  return { query, term, items, isPending, error }
}

function getChatTarget(chat: chathistory.ChatSummary): ChatTarget {
  return { chatId: chat.chatId }
}
