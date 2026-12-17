import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import ReplyText from './ReplyText.vue'

const LABELS = { openLabel: 'Open', undoLabel: 'Undo', undoneLabel: 'undone' }

const mountReply = (props: Partial<InstanceType<typeof ReplyText>['$props']> = {}) =>
  mount(ReplyText, { props: { ...LABELS, ...props } })

const getButton = (reply: ReturnType<typeof mountReply>, name: string) =>
  reply.findAll('button').find((one) => one.text() === name)

describe('an answer with no action', () => {
  it('shows its text and no buttons', () => {
    const reply = mountReply({ text: 'Peas can go out in March.' })
    expect(reply.text()).toBe('Peas can go out in March.')
    expect(reply.findAll('button')).toHaveLength(0)
  })
})

describe('an answer that did something', () => {
  it('says what it did and offers Open and Undo', () => {
    const reply = mountReply({ action: 'Added a row to Seeds' })
    expect(reply.text()).toContain('Added a row to Seeds')
    expect(getButton(reply, 'Open')).toBeDefined()
    expect(getButton(reply, 'Undo')).toBeDefined()
  })

  it('opens and undoes on the buttons', async () => {
    const reply = mountReply({ action: 'Added a row to Seeds' })
    await getButton(reply, 'Open')?.trigger('click')
    await getButton(reply, 'Undo')?.trigger('click')
    expect(reply.emitted('open')).toHaveLength(1)
    expect(reply.emitted('undo')).toHaveLength(1)
  })

  it('says it is undone and offers nothing once undone', () => {
    const reply = mountReply({ action: 'Added a row to Seeds', isUndone: true })
    expect(reply.text()).toContain('Added a row to Seeds — undone')
    expect(reply.findAll('button')).toHaveLength(0)
  })
})

it('draws what the answer lists under its text', () => {
  const reply = mount(ReplyText, {
    props: { ...LABELS, text: 'Three topics.' },
    slots: { default: '<ul><li>Beds</li></ul>' },
  })
  expect(reply.find('li').text()).toBe('Beds')
})
