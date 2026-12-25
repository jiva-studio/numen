import { describe, expect, it } from 'vitest'
import { getReplyLine, updateChat } from './chat'

describe('a chat', () => {
  it.each([
    ['the text of a reply that changed notes', 'Added peas', [{ path: 'Seeds.md' }], 'Added peas'],
    [
      'the notes a reply without text changed',
      '',
      [{ path: 'Lists/Seeds.md' }, { path: 'Beds.md' }],
      'Changed: Seeds, Beds',
    ],
    [
      'the deleted notes before the changed ones',
      '',
      [{ path: 'Seeds.md' }, { path: 'Old list.md', isDeleted: true }],
      'Deleted: Old list. Changed: Seeds',
    ],
    [
      'the notes a reply without text deleted',
      '',
      [{ path: 'Old.md', isDeleted: true }],
      'Deleted: Old',
    ],
  ])('shows %s in the answer card', (_, text, changes, preview) => {
    expect(getReplyLine({ text, changes, run: 'run-tidy' })).toBe(preview)
  })

  it('is previewed by a word of the change when a reply names neither text nor notes', () => {
    expect(getReplyLine({ text: '', run: 'run-tidy' })).toBe('Changed')
  })

  it('is titled by its first message, cut to one row', () => {
    const start = (text: string) =>
      updateChat([], 'Now', { chatId: 'chat', text, turn: { text, isMine: true } })
    expect(start('Peas in March')[0]?.title).toBe('Peas in March')
    expect(start('What should I plant along the south fence this spring?')[0]?.title).toBe(
      'What should I plant along the so…',
    )
    const chats = updateChat(start('Peas in March'), 'Later', {
      chatId: 'chat',
      text: 'Later question',
      turn: { text: 'Later question', isMine: true },
    })
    expect(chats[0]?.title).toBe('Peas in March')
  })
})
