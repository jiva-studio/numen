import { describe, expect, it, vi } from 'vitest'
import { shallowRef } from 'vue'
import type { chathistory } from '@numen/plugin-sdk/contracts'
import { chathistorytest } from '@numen/plugin-sdk/contracts/testing'
import { asFailure, asValue } from '@numen/result'
import type { Chat } from '../lib/chat'
import { useChatArchive } from './useChatArchive'

const at = '2026-12-01T10:00:00Z'
const selection = { chatId: 'draft' }
const missing = { code: 'not_found', message: 'Removed' }
const offline = { code: 'unavailable', message: 'Archive is offline' }

function createPage(
  ids: readonly string[],
  hasEarlier = false,
  hasLater = false,
): chathistory.MessagePage {
  return {
    chat: {
      chatId: selection.chatId,
      title: 'Draft',
      sourceRevision: 1,
      createdAt: at,
      lastMessageAt: at,
      lastModifiedAt: at,
    },
    revision: 1,
    messages: ids.map((messageId) => ({
      messageId,
      runId: 'run-' + messageId,
      role: 'assistant',
      sequence: 1,
      status: 'completed',
      isInterrupted: false,
      parentId: '',
      agent: 'numen',
      model: 'local',
      text: messageId,
      error: '',
      at,
    })),
    hasEarlier,
    hasLater,
  }
}

function createArchive(page = createPage(['one'])) {
  const history = chathistorytest.createMemoryArchive()
  const getMessages = vi.fn(history.getMessages).mockResolvedValue(asValue(page))
  const chats = shallowRef<readonly Chat[]>([])
  const readRunReplies = vi.fn(() => Promise.resolve(new Map()))
  const archive = useChatArchive({ ...history, getMessages }, chats, { readRunReplies })
  return { archive, chats, getMessages, readRunReplies }
}

describe('the archive window', () => {
  it('distinguishes a missing chat from an unreadable archive', async () => {
    const { archive, getMessages } = createArchive()
    getMessages.mockResolvedValueOnce(asFailure(missing)).mockResolvedValueOnce(asFailure(offline))
    expect(await archive.open(selection)).toStrictEqual(
      asFailure('This chat or message is unavailable.'),
    )
    expect(await archive.readTarget(selection, () => true)).toStrictEqual(
      asFailure(offline.message),
    )
    getMessages.mockResolvedValueOnce(asFailure(missing)).mockResolvedValueOnce(asFailure(offline))
    expect(await archive.readLatest(selection.chatId, 0)).toStrictEqual(asValue(undefined))
    expect(await archive.readLatest(selection.chatId, 0)).toStrictEqual(asFailure(offline.message))
    expect(archive.opened.value).toBeNull()
  })

  it('reads only a transcript at or after the requested time', async () => {
    const { archive, chats, readRunReplies } = createArchive(createPage(['one'], true, false))
    expect(await archive.readLatest(selection.chatId, Date.parse(at) + 1)).toStrictEqual(
      asValue(undefined),
    )
    expect(chats.value).toStrictEqual([])
    expect(readRunReplies).not.toHaveBeenCalled()
    const result = await archive.readLatest(selection.chatId, Date.parse(at))
    expect(result).toStrictEqual(asValue(chats.value[0]?.turns))
    expect(archive.opened.value).toStrictEqual({ ...selection, hasEarlier: true, hasLater: false })
    expect(readRunReplies).toHaveBeenCalledExactlyOnceWith(['run-one'], Date.parse(at))
  })

  it('asks for a page only when its boundary message and direction are available', async () => {
    const { archive, getMessages, chats } = createArchive(createPage([], true, true))
    await archive.loadEarlier()
    await archive.loadLater()
    await archive.open(selection)
    await archive.loadEarlier()
    await archive.loadLater()
    getMessages.mockResolvedValueOnce(asValue(createPage(['one'])))
    await archive.open(selection)
    await archive.loadEarlier()
    await archive.loadLater()
    chats.value = []
    await archive.loadEarlier()
    expect(getMessages).toHaveBeenCalledTimes(2)
  })

  it('keeps the page on an error or an overlapping response and retries the same boundary', async () => {
    const { archive, getMessages, chats, readRunReplies } = createArchive(
      createPage(['one'], false, true),
    )
    await archive.open(selection)
    getMessages.mockResolvedValueOnce(asFailure(offline))
    await archive.loadLater()
    expect(archive.catalogue.error.value).toStrictEqual(offline)
    getMessages.mockResolvedValueOnce(asValue(createPage(['one', 'two'])))
    await archive.loadLater()
    expect(chats.value[0]?.turns.map((turn) => turn.messageId)).toStrictEqual(['one'])
    expect(readRunReplies).toHaveBeenCalledTimes(1)
    getMessages.mockResolvedValueOnce(asValue(createPage(['two'])))
    await archive.loadLater()
    expect(getMessages).toHaveBeenLastCalledWith({ ...selection, afterId: 'one', limit: 20 })
    expect(chats.value[0]?.turns.map((turn) => turn.messageId)).toStrictEqual(['one', 'two'])
    expect(archive.opened.value).toStrictEqual({ ...selection, hasEarlier: false, hasLater: false })
    expect(readRunReplies).toHaveBeenLastCalledWith(['run-two'], Date.parse(at))
  })

  it('ignores a late earlier page after the visible transcript changes', async () => {
    const { archive, getMessages, chats } = createArchive(createPage(['two'], true))
    await archive.open(selection)
    getMessages.mockResolvedValueOnce(asValue(createPage(['one'])))
    const loading = archive.loadEarlier()
    const current = chats.value[0]!
    chats.value = [{ ...current, turns: [...current.turns, { text: 'New', isMine: true }] }]
    await loading
    expect(chats.value[0]?.turns.map((turn) => turn.text)).toStrictEqual(['two', 'New'])
  })

  it('does not replace a newer selection with a late page', async () => {
    const { archive, getMessages, chats } = createArchive(createPage(['two'], true))
    await archive.open(selection)
    getMessages.mockResolvedValueOnce(asValue(createPage(['one'])))
    const loading = archive.loadEarlier()
    const opening = archive.open(selection)
    await Promise.all([loading, opening])
    expect(chats.value[0]?.turns.map((turn) => turn.text)).toStrictEqual(['two'])
    expect(archive.opened.value?.hasEarlier).toBe(true)
  })

  it('keeps the most recent sixty messages when loading a later page', async () => {
    const ids = Array.from({ length: 61 }, (_, index) => String(index))
    const { archive, getMessages, chats } = createArchive(createPage(ids.slice(0, 60), false, true))
    await archive.open(selection)
    getMessages.mockResolvedValueOnce(asValue(createPage(['60'])))
    await archive.loadLater()
    expect(chats.value[0]?.turns.map((turn) => turn.messageId)).toStrictEqual(ids.slice(1))
    expect(archive.opened.value).toStrictEqual({ ...selection, hasEarlier: true, hasLater: false })
  })
})
