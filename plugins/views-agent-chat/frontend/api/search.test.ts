import { asFailure, asValue } from '@numen/plugin-sdk'
import { describe, expect, it, vi } from 'vitest'
import { createChatSearch } from './search'

describe('chat search', () => {
  it('reports an unavailable search when the host provides no index', async () => {
    const result = await createChatSearch(undefined)('wolves')
    expect(result).toMatchObject({ ok: false, error: { error: 'unavailable' } })
  })

  it.each(['searchNames', 'searchText'] as const)('keeps the failure of %s', async (method) => {
    const failure = asFailure({ error: 'unavailable', message: 'The index is unavailable' })
    const search = {
      searchNames: async () => asValue([]),
      searchText: async () => asValue([]),
      getIndexStats: vi.fn(),
      [method]: async () => failure,
    }
    expect(await createChatSearch(search)('wolves')).toBe(failure)
  })

  it('requests the history collection and keeps the title and two messages distinct', async () => {
    const collectionFilter = { pluginId: 'md.numen.agents.chat.history', collection: 'chats' }
    const source = { ...collectionFilter, groupId: 'chat' }
    const title = {
      target: { ...source, sourceId: 'chat' },
      title: 'Wolves',
      text: 'Wolves',
      matchRanges: [],
    }
    const search = {
      searchNames: vi.fn(async () =>
        asValue([title, { ...title, target: { ...title.target, pluginId: 'other' } }]),
      ),
      searchText: vi.fn(async () =>
        asValue([
          ...['first', 'second'].map((sourceId) => ({
            ...title,
            target: { ...source, sourceId },
            text: 'Same answer',
          })),
          { ...title, target: { ...title.target, collection: 'notes' } },
        ]),
      ),
      getIndexStats: vi.fn(),
    }
    const result = await createChatSearch(search)('wolves')
    const request = { query: 'wolves', kinds: ['plugin'], limit: 50, collectionFilter }
    expect(search.searchNames).toHaveBeenCalledWith(request)
    expect(search.searchText).toHaveBeenCalledWith({ ...request, mode: 'hybrid' })
    expect(result).toMatchObject({
      ok: true,
      value: [
        { chatId: 'chat', excerpt: '' },
        { chatId: 'chat', messageId: 'first', excerpt: 'Same answer' },
        { chatId: 'chat', messageId: 'second', excerpt: 'Same answer' },
      ],
    })
  })
})
