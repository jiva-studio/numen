import { describe, expect, it } from 'vitest'
import { asFailure, asValue, type Result } from '@numen/result'
import type { ChatTarget } from '@/features/agent-chat'
import { createChatLinkOpener } from './createChatLinkOpener'
import { useNavigationStack } from './useNavigationStack'

const chatId = 'a0bc98ef-5049-4a38-8ce4-67c774afa801'
const messageId = 'ad202bda-c58c-4fbb-b70f-0612fdcfeb93'
const otherId = 'bb57d76e-490f-47c1-8c05-d218d94aa086'
const address = `numen://chat/${chatId}`

function createLinks(
  read: (target: ChatTarget) => Promise<Result<undefined, string>>,
  canLeave = true,
) {
  const { stack } = useNavigationStack()
  const files: string[] = []
  const opened: string[] = []
  const errors: string[] = []
  const links = createChatLinkOpener({
    stack,
    read,
    leaveNote: () => Promise.resolve(canLeave),
    getScreen: () => undefined,
    onOpen: (id) => opened.push(id),
    onError: (message) => errors.push(message),
    openFile: (path) => files.push(path),
  })
  return { stack, links, files, opened, errors }
}

describe('chat links', () => {
  it('moves to another message in the same chat and keeps the original Back destination', async () => {
    const { stack, links } = createLinks(() => Promise.resolve(asValue(undefined)))
    const note = { kind: 'note', path: 'Draft.md' } as const
    stack.push(note)
    await links.follow(`${address}/${messageId}`, [])
    expect(stack.top.value).toMatchObject({ kind: 'chat', id: chatId, target: { messageId } })
    await links.open({ kind: 'chat', chatId, messageId: otherId })
    expect(stack.top.value).toMatchObject({
      kind: 'chat',
      id: chatId,
      target: { messageId: otherId },
    })
    expect(stack.depth.value).toBe(2)
    stack.back()
    expect(stack.top.value).toStrictEqual(note)
  })

  it('opens a whole chat and keeps ordinary passages on the file route', async () => {
    const { links, stack, files } = createLinks(() => Promise.resolve(asValue(undefined)))
    await links.follow(address, [])
    expect(stack.top.value).toMatchObject({
      kind: 'chat',
      id: chatId,
      target: { kind: 'chat', chatId },
    })
    await links.follow('numen:books%2FBook.pdf?start=1&length=5', [])
    expect(files).toEqual(['books/Book.pdf'])
  })

  it('reports invalid and missing targets without opening a file or changing the page', async () => {
    const { links, stack, errors, files } = createLinks(() =>
      Promise.resolve(asFailure('This chat or message is unavailable.')),
    )
    await links.follow('numen://chat/missing', [])
    await links.follow(`${address}/${messageId}`, [])
    expect(errors).toEqual(['This chat or message is unavailable.', 'This chat or message is unavailable.'])
    expect(stack.top.value).toBeNull()
    expect(files).toEqual([])
  })

  it('opens no chat over a note that cannot be left', async () => {
    const { links, stack, opened } = createLinks(() => Promise.resolve(asValue(undefined)), false)
    const note = { kind: 'note', path: 'Draft.md' } as const
    stack.push(note)

    await links.open({ kind: 'chat', chatId })

    expect(opened).toEqual([])
    expect(stack.top.value).toStrictEqual(note)
  })

  it('ignores a late response after a different link was selected', async () => {
    const { links, stack, opened } = createLinks(() => Promise.resolve(asValue(undefined)))
    const earlier = links.follow(`${address}/${messageId}`, [])
    await links.follow(`${address}/${otherId}`, [])
    await earlier
    expect(opened).toEqual([chatId])
    expect(stack.top.value).toMatchObject({ target: { messageId: otherId } })
  })
})
