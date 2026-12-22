import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import ReplyText from './ReplyText.vue'

const mountReply = (props: Partial<InstanceType<typeof ReplyText>['$props']> = {}) =>
  mount(ReplyText, { props: { openLabel: 'Open', ...props } })

describe('an answer with no action', () => {
  it('shows its text and no buttons', () => {
    const reply = mountReply({ text: 'Peas can go out in March.' })
    expect(reply.text()).toBe('Peas can go out in March.')
    expect(reply.findAll('button')).toHaveLength(0)
  })
})

describe('an answer that did something', () => {
  it('says what it did and opens it on Open', async () => {
    const reply = mountReply({ action: 'Added a row to Seeds' })
    expect(reply.text()).toContain('Added a row to Seeds')
    const buttons = reply.findAll('button')
    expect(buttons.map((one) => one.text())).toEqual(['Open'])
    await buttons[0]!.trigger('click')
    expect(reply.emitted('open')).toHaveLength(1)
  })
})

describe('an answer with actions under it', () => {
  it('shows each action after its text and reports the pressed one', async () => {
    const reply = mountReply({ text: 'Added peas', actions: [{ id: 'undo', text: 'Undo' }] })
    expect(reply.text()).toBe('Added peasUndo')
    await reply.get('button').trigger('click')
    expect(reply.emitted('act')).toEqual([['undo']])
  })

  it('says its note in a status region', () => {
    const reply = mountReply({ text: 'Added peas', note: 'Undone: Seeds' })
    expect(reply.get('[role="status"]').text()).toBe('Undone: Seeds')
  })
})

it('draws what the answer lists under its text', () => {
  const reply = mount(ReplyText, {
    props: { openLabel: 'Open', text: 'Three topics.' },
    slots: { default: '<ul><li>Beds</li></ul>' },
  })
  expect(reply.find('li').text()).toBe('Beds')
})
