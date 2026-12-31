import { asFailure, asValue, type SearchHit, type SearchHost } from '@numen/plugin-sdk'
import type { chathistory } from '@numen/plugin-sdk/contracts'
import { effectScope, ref } from 'vue'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createChatSearch } from '../api/search'
import type { Conversation } from '../thread'
import type { ChatSearch } from '../types'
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

function createHistory(searchChats?: ChatSearch) {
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
  const { rows, catalogue } = scope.run(() => {
    const history = useAgentHistory(
      {
        api,
        chatId: 'open',
        search: searchChats ?? createChatSearch(search),
        open: async () => undefined,
        start: async () => undefined,
        close: () => undefined,
      },
      conversation,
      null,
    )
    history.catalogue.open().catch(() => undefined)
    return { rows: useHistoryRows(history), catalogue: history.catalogue }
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
  return { rows, catalogue, changeChats, holdAnswer, getTitles, stop: () => scope.stop() }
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

  it('shows chat dates by the selected sort field and includes the year for older chats', async () => {
    vi.setSystemTime(new Date(2026, 5, 1))
    const { rows, catalogue, stop } = createHistory()
    await vi.advanceTimersByTimeAsync(0)
    catalogue.rows.value = [
      {
        ...getSummary('wolves', 'Wolves'),
        lastMessageAt: new Date(2026, 2, 7, 0, 8).toISOString(),
        lastModifiedAt: new Date(2025, 10, 2, 16, 5).toISOString(),
      },
    ]
    expect(rows.items.value).toEqual([
      {
        target: { chatId: 'wolves' },
        text: 'Wolves',
        title: { before: 'Wolves', match: '', after: '' },
        date: '7 Mar · 00:08',
        excerpt: undefined,
      },
    ])
    expect(rows.status.value).toBe('')
    catalogue.order.value = { sort: 'lastModifiedAt', order: 'desc' }
    expect(rows.items.value[0]?.date).toBe('2 Nov 2025 · 16:05')
    stop()
  })

  it('shows an empty catalogue only after loading and translates catalogue errors', async () => {
    const { rows, catalogue, stop } = createHistory()
    expect(rows.status.value).toBe('')
    await vi.advanceTimersByTimeAsync(0)
    catalogue.rows.value = []
    expect(rows.status.value).toBe('No chats yet')
    catalogue.error.value = { code: 'unavailable', message: 'chat.unavailable' }
    expect(rows.status.value).toBe('This chat or message is unavailable.')
    stop()
  })

  it('uses the first supplied range on the title or message that matched', async () => {
    const ranges = [
      { start: 0, end: 5 },
      { start: 6, end: 10 },
    ]
    const title = { chatId: 'one', title: 'Packs at dusk', excerpt: '', ranges }
    const message = {
      chatId: 'two',
      messageId: 'reply',
      title: 'Notes',
      excerpt: 'Packs of wolves',
      ranges,
    }
    const { rows, stop } = createHistory(async () => asValue([title, message]))
    rows.query.value = 'wolf'
    await vi.advanceTimersByTimeAsync(250)
    expect(rows.items.value).toEqual([
      {
        target: title,
        text: title.title,
        title: { before: '', match: 'Packs', after: ' at dusk' },
        excerpt: { before: '', match: '', after: '' },
        date: '',
      },
      {
        target: message,
        text: message.title,
        title: { before: 'Notes', match: '', after: '' },
        excerpt: { before: '', match: 'Packs', after: ' of wolves' },
        date: '',
      },
    ])
    stop()
  })

  it('finds the first case-insensitive match without ranges and preserves unmatched text', async () => {
    const { rows, stop } = createHistory(async () =>
      asValue([
        { chatId: 'one', title: 'A Wolf and a wolf', excerpt: '' },
        { chatId: 'two', messageId: 'reply', title: 'Notes', excerpt: 'WOLF at dusk' },
      ]),
    )
    rows.query.value = ' wOlF '
    await vi.advanceTimersByTimeAsync(250)
    expect(rows.items.value[0]?.title).toEqual({
      before: 'A ',
      match: 'Wolf',
      after: ' and a wolf',
    })
    expect(rows.items.value[1]?.title).toEqual({ before: 'Notes', match: '', after: '' })
    expect(rows.items.value[1]?.excerpt).toEqual({ before: '', match: 'WOLF', after: ' at dusk' })
    stop()
  })

  it('waits for the latest trimmed query and cancels an earlier timer', async () => {
    const lookup = vi.fn<ChatSearch>().mockResolvedValue(asValue([]))
    const { rows, stop } = createHistory(lookup)
    await vi.advanceTimersByTimeAsync(0)
    expect(rows.query.value).toBe('')
    expect(rows.isPending.value).toBe(false)
    rows.query.value = 'wolf'
    await vi.advanceTimersByTimeAsync(100)
    expect(rows.isPending.value).toBe(true)
    expect(rows.items.value).toEqual([])
    expect(rows.status.value).toBe('')
    rows.query.value = ' fox '
    await vi.advanceTimersByTimeAsync(249)
    expect(lookup).not.toHaveBeenCalled()
    await vi.advanceTimersByTimeAsync(1)
    expect(lookup).toHaveBeenCalledExactlyOnceWith('fox')
    expect(rows.status.value).toBe('No matches')
    rows.query.value = '  '
    await vi.advanceTimersByTimeAsync(250)
    expect(lookup).toHaveBeenCalledTimes(1)
    expect(rows.isPending.value).toBe(false)
    expect(rows.items.value[0]?.text).toBe('Wolves')
    stop()
  })

  it('ignores a late answer after a newer search succeeds', async () => {
    let release: () => void = () => undefined
    const delayed = new Promise<void>((resolve) => {
      release = resolve
    })
    const lookup = vi
      .fn<ChatSearch>()
      .mockImplementationOnce(async () => {
        await delayed
        return asValue([{ chatId: 'one', title: 'Wolves', excerpt: '' }])
      })
      .mockResolvedValueOnce(asValue([{ chatId: 'two', title: 'Foxes', excerpt: '' }]))
    const { rows, getTitles, stop } = createHistory(lookup)
    rows.query.value = 'wolf'
    await vi.advanceTimersByTimeAsync(250)
    rows.query.value = 'fox'
    await vi.advanceTimersByTimeAsync(250)
    expect(getTitles()).toEqual(['Foxes'])
    release()
    await vi.advanceTimersByTimeAsync(0)
    expect(getTitles()).toEqual(['Foxes'])
    expect(rows.isPending.value).toBe(false)
    stop()
  })

  it('reports a search failure and clears it on the next query', async () => {
    const lookup = vi
      .fn<ChatSearch>()
      .mockResolvedValueOnce(asFailure({ error: 'unavailable', message: 'Index unavailable' }))
      .mockResolvedValueOnce(asValue([]))
    const { rows, stop } = createHistory(lookup)
    rows.query.value = 'wolf'
    await vi.advanceTimersByTimeAsync(250)
    expect(rows.items.value).toEqual([])
    expect(rows.status.value).toBe('Index unavailable')
    rows.query.value = 'fox'
    await vi.advanceTimersByTimeAsync(0)
    expect(rows.status.value).toBe('')
    await vi.advanceTimersByTimeAsync(250)
    expect(rows.status.value).toBe('No matches')
    stop()
  })
})
