import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import type { VaultFile } from '@/entities/file'
import ChatTurn from './ChatTurn.vue'

const FILES: readonly VaultFile[] = [
  { path: 'Seeds.md', title: 'Seeds', folder: '', kind: 'text', isNote: true, isAbsent: false },
]

describe('a turn of a chat', () => {
  it('draws the person in a bubble', () => {
    const turn = mount(ChatTurn, {
      props: { turn: { isMine: true, text: 'Add peas' }, files: FILES },
    })
    expect(turn.get('.message-bubble').text()).toBe('Add peas')
  })

  it('renders the reply Markdown and opens a vault link through the chat', async () => {
    const turn = mount(ChatTurn, {
      props: {
        turn: {
          isMine: false,
          text: '**Seeds**\n\n- [Open seeds](numen:Seeds.md?start=4&length=8)\n- `water()`',
        },
        files: FILES,
      },
    })

    expect(turn.get('strong').text()).toBe('Seeds')
    expect(turn.findAll('li')).toHaveLength(2)
    expect(turn.get('code').text()).toBe('water()')
    await turn.get('a').trigger('click')
    expect(turn.emitted('open')).toEqual([['Seeds.md']])
  })

  it('keeps active HTML and unsafe link schemes inert', () => {
    const turn = mount(ChatTurn, {
      props: {
        turn: {
          isMine: false,
          text: '<script>alert(1)</script>\n\n[Bad](javascript:alert%281%29)',
        },
        files: FILES,
      },
    })

    expect(turn.find('script').exists()).toBe(false)
    expect(turn.find('a').exists()).toBe(false)
    expect(turn.text()).toContain('<script>')
  })

  it('opens known wiki links and blocks paths outside the current vault', async () => {
    const turn = mount(ChatTurn, {
      props: {
        turn: {
          isMine: false,
          text: '[[Seeds|Seed list]] and [Outside](numen:%2E%2E%2FPrivate.md)',
        },
        files: FILES,
      },
    })
    const [wiki, outside] = turn.findAll('a')
    expect(wiki?.text()).toBe('Seed list')
    await wiki?.trigger('click')
    await outside?.trigger('click')
    expect(turn.emitted('open')).toEqual([['Seeds.md']])
  })

  it('names the notes the agent changed by their titles, and opens the one pressed', async () => {
    const turn = mount(ChatTurn, {
      props: {
        turn: {
          isMine: false,
          text: '',
          changes: [
            { action: 'Write Note', path: 'Plans/Beds 2027.md' },
            { action: 'Write Note', path: 'Lists/seeds.md' },
          ],
        },
        files: [{ ...FILES[0]!, path: 'Lists/seeds.md', title: 'Seeds to buy' }],
      },
    })
    const names = turn.findAll('li button')
    expect(names.map((name) => name.text())).toEqual(['Beds 2027', 'Seeds to buy'])
    await names[1]?.trigger('click')
    expect(turn.emitted('open')).toEqual([['Lists/seeds.md']])
  })

  it('lists the deleted notes first', () => {
    const turn = mount(ChatTurn, {
      props: {
        turn: {
          isMine: false,
          text: '',
          changes: [
            { action: 'Write Note', path: 'Seeds.md' },
            { action: 'Remove Notes', path: 'Old list.md', isDeleted: true },
          ],
        },
        files: FILES,
      },
    })
    expect(turn.findAll('li').map((item) => item.text())).toEqual(['Old list', 'Seeds'])
  })

  it('keeps the reply after its undo, says what was undone and offers no Undo', () => {
    const turn = mount(ChatTurn, {
      props: {
        turn: {
          isMine: false,
          text: 'Added peas',
          changes: [{ action: 'Write Note', path: 'Seeds.md' }],
          run: 'run-peas',
          undo: { isOffered: false, note: 'Undone: Seeds' },
        },
        files: FILES,
      },
    })
    expect(turn.text()).toContain('Added peas')
    expect(turn.get('[role="status"]').text()).toBe('Undone: Seeds')
    expect(turn.find('button').exists()).toBe(false)
  })

  it('offers Undo again under the line that says why it failed', async () => {
    const turn = mount(ChatTurn, {
      props: {
        turn: {
          isMine: false,
          text: 'Added peas',
          run: 'run-peas',
          undo: { isOffered: true, note: 'The vault is not open' },
        },
        files: FILES,
      },
    })
    expect(turn.get('[role="status"]').text()).toBe('The vault is not open')
    await turn.get('button').trigger('click')
    expect(turn.emitted('undo')).toHaveLength(1)
  })

  it('lists the notes the agent grouped, each opening its note', async () => {
    const turn = mount(ChatTurn, {
      props: {
        turn: {
          isMine: false,
          text: 'One topic.',
          groups: [{ name: 'Plans', paths: ['Seeds.md'] }],
        },
        files: FILES,
      },
    })
    expect(turn.get('.chat-turn__name').text()).toBe('Plans')
    await turn.get('.list-row').trigger('click')
    expect(turn.emitted('open')).toEqual([['Seeds.md']])
  })
})
