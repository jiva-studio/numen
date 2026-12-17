import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import type { HomeVault } from '../../lib/home'
import ChatTurn from './ChatTurn.vue'

const VAULT: HomeVault = {
  id: 'garden',
  name: 'Garden',
  initial: 'G',
  hue: 4,
  items: [{ path: 'Seeds.md', title: 'Seeds', folder: '', kind: 'text' }],
}

describe('a turn of a chat', () => {
  it('draws the person in a bubble', () => {
    const turn = mount(ChatTurn, {
      props: { turn: { isMine: true, text: 'Add peas' }, vault: VAULT },
    })
    expect(turn.get('.message-bubble').text()).toBe('Add peas')
  })

  it('offers to open the note the agent changed, and to undo it', async () => {
    const turn = mount(ChatTurn, {
      props: {
        turn: { isMine: false, text: '', action: 'Added peas', path: 'Seeds.md' },
        vault: VAULT,
      },
    })
    const [open, undo] = turn.findAll('.reply-text__button')
    await open!.trigger('click')
    await undo!.trigger('click')
    expect(turn.emitted('open')).toEqual([['Seeds.md']])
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
        vault: VAULT,
      },
    })
    expect(turn.get('.chat-turn__name').text()).toBe('Plans')
    await turn.get('.list-row').trigger('click')
    expect(turn.emitted('open')).toEqual([['Seeds.md']])
  })
})
