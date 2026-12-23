import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import ReplyText from './ReplyText.vue'

const WORDS = { deleted: 'Deleted', getMore: (count: number) => `${count} more` }

const UNDO = [{ id: 'undo', text: 'Undo' }]

const createChange = (text: string, isDeleted = false) => ({ id: `${text}.md`, text, isDeleted })

const mountReply = (props: Partial<InstanceType<typeof ReplyText>['$props']> = {}) =>
  mount(ReplyText, { props: { changeWords: WORDS, ...props } })

const listItems = (reply: ReturnType<typeof mountReply>) =>
  reply.findAll('li').map((item) => item.text())

describe('an answer that changed nothing', () => {
  it('shows its text and no buttons', () => {
    const reply = mountReply({ text: 'Peas can go out in March.' })
    expect(reply.text()).toBe('Peas can go out in March.')
    expect(reply.findAll('button')).toHaveLength(0)
  })

  it('draws what the answer lists under its text', () => {
    const reply = mount(ReplyText, {
      props: { changeWords: WORDS, text: 'Three topics.' },
      slots: { default: '<ul><li>Beds</li></ul>' },
    })
    expect(reply.find('li').text()).toBe('Beds')
  })
})

describe('an answer that changed notes', () => {
  it('lists the notes and then its actions, and reports the note and the action pressed', async () => {
    const reply = mountReply({
      changes: [createChange('Seeds'), createChange('Beds')],
      actions: UNDO,
    })
    expect(listItems(reply)).toEqual(['Seeds', 'Beds', 'Undo'])

    const [, beds, undo] = reply.findAll('button')
    await beds?.trigger('click')
    await undo?.trigger('click')

    expect(reply.emitted('open')).toEqual([['Beds.md']])
    expect(reply.emitted('act')).toEqual([['undo']])
  })

  it('marks a deleted note and does not offer to open it', () => {
    const reply = mountReply({ changes: [createChange('Old list', true), createChange('Seeds')] })
    const [deleted, changed] = reply.findAll('li')
    expect(deleted?.text()).toBe('Old list')
    expect(deleted?.get('[role="img"]').attributes('aria-label')).toBe('Deleted')
    expect(deleted?.find('button').exists()).toBe(false)
    expect(changed?.find('[role="img"]').exists()).toBe(false)
  })

  it('shows five of many notes with the count of the others, and all of them on a tap', async () => {
    const names = ['Seeds', 'Beds', 'Compost', 'Kale', 'Tools', 'Peas', 'Water']
    const reply = mountReply({ changes: names.map((name) => createChange(name)), actions: UNDO })
    expect(listItems(reply)).toEqual([...names.slice(0, 5), '2 more', 'Undo'])

    await reply.findAll('button')[5]?.trigger('click')

    expect(listItems(reply)).toEqual([...names, 'Undo'])
  })

  it('shows a sixth note in place of a count of one', () => {
    const names = ['Seeds', 'Beds', 'Compost', 'Kale', 'Tools', 'Peas']
    const reply = mountReply({ changes: names.map((name) => createChange(name)) })
    expect(listItems(reply)).toEqual(names)
  })

  it('offers its actions when it names no note', () => {
    expect(listItems(mountReply({ actions: UNDO }))).toEqual(['Undo'])
  })

  it('says how its undo went in a status region before the list', () => {
    const reply = mountReply({ changes: [createChange('Seeds')], note: 'Not undone' })
    expect(reply.get('[role="status"]').text()).toBe('Not undone')
    expect(reply.text()).toBe('Not undoneSeeds')
  })
})
