import { computed, ref, shallowRef, watch } from 'vue'
import { getCurrentDate, reportFailure, runInBackground } from '@numen/ui'
import { t } from '../lib/t'
import type { chathistory } from '@numen/plugin-sdk/contracts'
import type { ChatHit, ChatTarget } from '../types'
import type { Failure, TextRange } from '@numen/plugin-sdk'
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
  const calendar = message.getFullYear() === getCurrentDate().getFullYear() ? date : dated
  return calendar.format(message) + ' · ' + time.format(message)
}

function getExcerpt(text: string, query: string, range?: TextRange) {
  const start = range?.start ?? text.toLowerCase().indexOf(query.toLowerCase())
  if (start < 0) return { before: text, match: '', after: '' }
  const end = range?.end ?? start + query.length
  return {
    before: text.slice(0, start),
    match: text.slice(start, end),
    after: text.slice(end),
  }
}

export function useHistoryRows(history: History) {
  const query = ref('')
  const term = computed(() => query.value.trim())
  const hits = shallowRef<readonly ChatHit[]>([])
  const isPending = ref(false)
  const error = shallowRef<Failure>()
  const { catalogue } = history
  const items = computed(() => {
    if (term.value) {
      return hits.value.map((hit) => ({
        target: hit,
        text: hit.title,
        title: getExcerpt(hit.title, term.value, hit.messageId ? undefined : hit.ranges?.[0]),
        excerpt: getExcerpt(hit.excerpt, term.value, hit.messageId ? hit.ranges?.[0] : undefined),
        date: '',
      }))
    }
    return catalogue.rows.value.map((chat) => ({
      target: getChatTarget(chat),
      text: chat.title,
      title: { before: chat.title, match: '', after: '' },
      date: formatChatDate(chat[catalogue.order.value.sort]),
      excerpt: undefined,
    }))
  })

  watch([term, catalogue.rows], ([text], [previous], onCleanup) => {
    if (text !== previous) {
      hits.value = []
      error.value = undefined
      isPending.value = !!text
    }
    if (!text) return
    let isCurrent = true
    async function readMatches() {
      const result = await history.actions.search(text)
      if (!isCurrent) return
      isPending.value = false
      hits.value = result.ok ? result.value : []
      error.value = result.ok ? undefined : result.error
    }
    const timer = setTimeout(() => runInBackground(readMatches(), reportFailure), 250)
    onCleanup(() => {
      clearTimeout(timer)
      isCurrent = false
    })
  })

  const status = computed(() => {
    if (isPending.value || catalogue.isLoading.value) return ''
    if (error.value?.message) return error.value.message
    if (catalogue.error.value) return catalogue.error.value.message
    if (items.value.length) return ''
    return term.value ? t('history.noMatches') : t('history.noChats')
  })
  return { query, term, items, isPending, status }
}

function getChatTarget(chat: chathistory.ChatSummary): ChatTarget {
  return { chatId: chat.chatId }
}
