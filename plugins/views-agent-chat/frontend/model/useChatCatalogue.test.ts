import { asValue, type Result } from '@numen/plugin-sdk'
import type { chathistory } from '@numen/plugin-sdk/contracts'
import { effectScope } from 'vue'
import { describe, expect, it, vi } from 'vitest'
import { useChatCatalogue } from './useChatCatalogue'

function createPage(chatId: string, revision: number, nextCursor = ''): chathistory.ChatPage {
  const date = '2026-12-24T12:00:00Z'
  return {
    revision,
    nextCursor,
    chats: [
      {
        chatId,
        sourceRevision: revision,
        title: 'Draft',
        createdAt: date,
        lastMessageAt: date,
        lastModifiedAt: date,
      },
    ],
  }
}

async function* watchChanges(_revision: number, signal: AbortSignal) {
  await new Promise<void>((resolve) => signal.addEventListener('abort', () => resolve()))
  return null
}

type PageResult = Result<chathistory.ChatPage, chathistory.HistoryError>

function createCatalogue() {
  const listChats = vi.fn<(query: chathistory.ChatQuery) => Promise<PageResult>>()
  const scope = effectScope()
  const catalogue = scope.run(() => useChatCatalogue({ listChats, watchChanges }))!
  return { listChats, catalogue, stop: () => scope.stop() }
}

describe('chat catalogue', () => {
  it('keeps equally titled conversations separate across pages', async () => {
    const { listChats, catalogue, stop } = createCatalogue()
    listChats
      .mockResolvedValueOnce(asValue(createPage('one', 1, 'next')))
      .mockResolvedValueOnce(asValue(createPage('two', 1)))
    await catalogue.open()
    await catalogue.loadMore()
    expect(listChats).toHaveBeenLastCalledWith({
      sort: 'lastMessageAt',
      order: 'desc',
      cursor: 'next',
    })
    expect(catalogue.rows.value.map((row) => row.chatId)).toEqual(['one', 'two'])
    stop()
  })

  it('starts over when the catalogue changes between pages', async () => {
    const { listChats, catalogue, stop } = createCatalogue()
    listChats
      .mockResolvedValueOnce(asValue(createPage('one', 1, 'next')))
      .mockResolvedValueOnce(asValue(createPage('two', 2)))
      .mockResolvedValueOnce(asValue(createPage('three', 2)))
    await catalogue.open()
    await catalogue.loadMore()
    expect(catalogue.rows.value).toEqual(createPage('three', 2).chats)
    stop()
  })

  it('ignores an earlier sort request that finishes after the newer one', async () => {
    const { listChats, catalogue, stop } = createCatalogue()
    let finish: (value: PageResult) => void = () => undefined
    const first = new Promise<PageResult>((resolve) => {
      finish = resolve
    })
    listChats.mockReturnValueOnce(first).mockResolvedValueOnce(asValue(createPage('new', 2)))
    const pending = catalogue.open()
    await catalogue.open({ sort: 'lastModifiedAt', order: 'asc' })
    finish(asValue(createPage('old', 1)))
    await pending
    expect(catalogue.rows.value).toEqual(createPage('new', 2).chats)
    stop()
  })
})
