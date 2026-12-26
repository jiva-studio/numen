import { asFailure, asValue, type Result } from '@numen/plugin-sdk'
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
}

type PageResult = Result<chathistory.ChatPage, chathistory.HistoryError>

function createCatalogue(watch: chathistory.ChatHistoryApi['watchChanges'] = watchChanges) {
  const listChats = vi.fn<(query: chathistory.ChatQuery) => Promise<PageResult>>()
  const scope = effectScope()
  const catalogue = scope.run(() => useChatCatalogue({ listChats, watchChanges: watch }))!
  return { listChats, catalogue, stop: () => scope.stop() }
}

describe('chat catalogue', () => {
  it('reloads the list for a change and reports a stream error before reconnecting', async () => {
    const failure = { code: 'unavailable', message: 'Disconnected' }
    const { catalogue, listChats, stop } = createCatalogue(async function* () {
      yield asValue(2)
      yield asFailure(failure)
    })
    listChats
      .mockResolvedValueOnce(asValue(createPage('one', 1)))
      .mockResolvedValueOnce(asValue(createPage('two', 2)))
    await catalogue.open()
    await vi.waitFor(() => expect(catalogue.error.value).toEqual(failure))
    expect(catalogue.rows.value).toEqual(createPage('two', 2).chats)
    stop()
  })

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

  it('keeps the loaded pages when the list is read again after a change', async () => {
    const { listChats, catalogue, stop } = createCatalogue()
    listChats
      .mockResolvedValueOnce(asValue(createPage('one', 1, 'next')))
      .mockResolvedValueOnce(asValue(createPage('two', 1)))
      .mockResolvedValueOnce(asValue(createPage('one', 2, 'next')))
      .mockResolvedValueOnce(asValue(createPage('two', 2)))
    await catalogue.open()
    await catalogue.loadMore()
    await catalogue.open()
    expect(catalogue.rows.value.map((row) => row.chatId)).toEqual(['one', 'two'])
    stop()
  })

  it('reads the loaded pages again when the catalogue changes between pages', async () => {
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
