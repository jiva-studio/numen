import { asValue, type SearchHit, type SearchHost } from '@numen/plugin-sdk'
import type { chathistory } from '@numen/plugin-sdk/contracts'
import { effectScope, ref } from 'vue'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createChatSearch } from '../api/search'
import type { Conversation } from '../thread'
import { useAgentHistory } from './useAgentHistory'
import { useHistoryRows } from './useHistoryRows'

const date = '2026-01-01T00:00:00Z'

function getSummary(chatId: string, title: string): chathistory.ChatSummary {
  return {
    chatId,
    title,
    sourceRevision: 1,
    createdAt: date,
    lastMessageAt: date,
    lastModifiedAt: date,
  }
}

function getHit(chatId: string, title: string): SearchHit {
  return {
    target: {
      pluginId: 'md.numen.agents.chat.history',
      collection: 'chats',
      groupId: chatId,
      sourceId: chatId,
    },
    title,
    text: title,
    matchRanges: [],
  }
}

function createHistory() {
  let chats = [getSummary('wolves', 'Wolves')]
  let revision = 1
  let hits = [getHit('wolves', 'Wolves')]
  let answer = Promise.resolve()
  let change: () => void = () => undefined
  const search: SearchHost = {
    searchNames: async () => {
      const found = hits
      await answer
      return asValue(found)
    },
    searchText: async () => asValue([]),
    getIndexStats: vi.fn(),
  }
  const api: chathistory.ChatHistoryApi = {
    listChats: async () => asValue({ chats, revision, nextCursor: '' }),
    getMessages: vi.fn(),
    turns: { beginTurn: vi.fn(), finishTurn: vi.fn() },
    renameChat: async () => asValue(undefined),
    deleteChat: async () => asValue(undefined),
    async *watchChanges(_, signal) {
      while (!signal.aborted) {
        await new Promise<void>((resolve) => {
          change = resolve
          signal.addEventListener('abort', () => resolve())
        })
        if (!signal.aborted) yield asValue(revision)
      }
    },
  }
  const conversation: Conversation = {
    turns: ref([]),
    isAnswerPending: ref(false),
    ask: async () => undefined,
    getSourcePath: () => null,
    stop: () => undefined,
  }
  const scope = effectScope()
  const rows = scope.run(() => {
    const history = useAgentHistory(
      {
        api,
        chatId: 'open',
        search: createChatSearch(search),
        open: async () => undefined,
        start: async () => undefined,
        close: () => undefined,
      },
      conversation,
      null,
    )
    history.catalogue.open().catch(() => undefined)
    return useHistoryRows(history)
  })!
  function changeChats(titles: readonly string[]) {
    chats = titles.map((title) => getSummary(title.toLowerCase(), title))
    hits = titles.map((title) => getHit(title.toLowerCase(), title))
    revision++
    change()
  }
  function holdAnswer() {
    let release: () => void = () => undefined
    answer = new Promise((resolve) => (release = resolve))
    return () => release()
  }
  const getTitles = () => rows.items.value.map((row) => row.text)
  return { rows, changeChats, holdAnswer, getTitles, stop: () => scope.stop() }
}

describe('chat search rows', () => {
  beforeEach(() => {
    vi.useFakeTimers()
  })
  afterEach(() => {
    vi.useRealTimers()
  })

  async function search() {
    const history = createHistory()
    await vi.advanceTimersByTimeAsync(0)
    history.rows.query.value = 'wol'
    await vi.advanceTimersByTimeAsync(250)
    expect(history.getTitles()).toEqual(['Wolves'])
    return history
  }

  it('keeps the results while a changed chat list is searched again', async () => {
    const { rows, changeChats, holdAnswer, getTitles, stop } = await search()
    const release = holdAnswer()
    changeChats(['Wolverines'])
    await vi.advanceTimersByTimeAsync(0)
    expect(getTitles()).toEqual(['Wolves'])
    await vi.advanceTimersByTimeAsync(250)
    expect(getTitles()).toEqual(['Wolves'])
    expect(rows.status.value).toBe('')
    release()
    await vi.advanceTimersByTimeAsync(0)
    expect(getTitles()).toEqual(['Wolverines'])
    stop()
  })

  it('drops a deleted chat once the new answer arrives', async () => {
    const { rows, changeChats, getTitles, stop } = await search()
    changeChats([])
    await vi.advanceTimersByTimeAsync(250)
    expect(getTitles()).toEqual([])
    expect(rows.status.value).toBe('No matches')
    stop()
  })

  it('clears the results of the previous query at once', async () => {
    const { rows, getTitles, stop } = await search()
    rows.query.value = 'fox'
    await vi.advanceTimersByTimeAsync(0)
    expect(getTitles()).toEqual([])
    stop()
  })
})
