import { asValue } from '@numen/plugin-sdk'
import { describe, expect, it, vi } from 'vitest'
import { createChatSearch } from './search'

describe('chat search', () => {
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
      searchNames: vi.fn(async () => asValue([title])),
      searchText: vi.fn(async () =>
        asValue(
          ['first', 'second'].map((sourceId) => ({
            ...title,
            target: { ...source, sourceId },
            text: 'Same answer',
          })),
        ),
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
