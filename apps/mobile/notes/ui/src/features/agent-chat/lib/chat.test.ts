import { describe, expect, it } from 'vitest'
import { getChatPreview, getChatTitle } from './chat'

describe('a chat', () => {
  it('is previewed by the last action, else the last text', () => {
    const turns = [
      { isMine: true, text: 'Add peas' },
      { isMine: false, text: '', action: 'Added peas' },
    ]
    expect(getChatPreview({ id: 'a', title: 'Peas', when: 'Now', turns })).toBe('Added peas')
    expect(getChatPreview({ id: 'a', title: 'Peas', when: 'Now', turns: turns.slice(0, 1) })).toBe(
      'Add peas',
    )
  })

  it('is titled by its first message, cut to one row', () => {
    expect(getChatTitle('Peas in March')).toBe('Peas in March')
    expect(getChatTitle('What should I plant along the south fence this spring?')).toBe(
      'What should I plant along the so…',
    )
  })
})
