import { describe, expect, it } from 'vitest'
import { getChatPreview, getChatTitle } from './chat'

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
  ])('is previewed by %s', (_, text, changes, preview) => {
    const turns = [
      { isMine: true, text: 'Tidy up' },
      { isMine: false, text, changes, run: 'run-tidy' },
    ]
    expect(getChatPreview({ id: 'a', title: 'Tidy up', when: 'Now', turns })).toBe(preview)
  })

  it('is previewed by a word of the change when a reply names neither text nor notes', () => {
    const turns = [{ isMine: false, text: '', run: 'run-tidy' }]
    expect(getChatPreview({ id: 'a', title: 'Tidy up', when: 'Now', turns })).toBe('Changed')
  })

  it('is titled by its first message, cut to one row', () => {
    expect(getChatTitle('Peas in March')).toBe('Peas in March')
    expect(getChatTitle('What should I plant along the south fence this spring?')).toBe(
      'What should I plant along the so…',
    )
  })
})
