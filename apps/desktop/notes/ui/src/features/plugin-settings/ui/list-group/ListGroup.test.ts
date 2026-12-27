/** The card of a list setting in jsdom: its rows, the row of a new item, and what it emits. */
import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import { WORDS } from '../../words'
import ListGroup from './ListGroup.vue'
import type { ListGroupProps } from './ListGroup.types'

const createCard = (overrides: Partial<ListGroupProps> = {}) => {
  const card = mount(ListGroup, {
    props: {
      at: 'folders',
      name: 'Ignored folders',
      detail: 'Folders whose notes are not searched for tasks',
      items: ['templates', 'archive/old'],
      words: WORDS,
      ...overrides,
    },
  })
  const press = (label: string) => card.get(`button[aria-label="${label}"]`).trigger('click')
  const type = async (text: string) => {
    await press('Add')
    const field = card.get('input')
    await field.setValue(text)
    return field
  }
  return { card, press, type }
}

describe('the card of a list setting', () => {
  it('has the name of the setting as its title, Add in its header, the description and a row per item', () => {
    const { card } = createCard()

    expect(card.get('h3').text()).toBe('Ignored folders')
    expect(card.find('header button[aria-label="Add"]').exists()).toBe(true)
    expect(card.text()).toContain('Folders whose notes are not searched for tasks')
    expect(card.findAll('li').map((one) => one.text())).toStrictEqual(['templates', 'archive/old'])
    expect(card.text()).not.toContain('No items')
  })

  it('says that an empty list has no items', () => {
    const { card } = createCard({ items: [] })

    expect(card.findAll('li')).toHaveLength(0)
    expect(card.text()).toContain('No items')
  })

  it('has no field for a new item until Add is pressed', async () => {
    const { card, press } = createCard()

    expect(card.find('input').exists()).toBe(false)
    await press('Add')

    expect(card.find('input').exists()).toBe(true)
  })

  it('adds the trimmed text on Enter', async () => {
    const { card, type } = createCard()

    const field = await type('  drafts ')
    await field.trigger('keydown', { key: 'Enter' })

    expect(card.emitted('add')).toStrictEqual([['drafts']])
    expect(card.find('input').exists()).toBe(false)
  })

  it('adds the text when the field is left', async () => {
    const { card, type } = createCard()

    const field = await type('drafts')
    await field.trigger('blur')

    expect(card.emitted('add')).toStrictEqual([['drafts']])
    expect(card.find('input').exists()).toBe(false)
  })

  it('adds nothing on Escape and closes the field', async () => {
    const { card, type } = createCard()

    const field = await type('drafts')
    await field.trigger('keydown', { key: 'Escape' })

    expect(card.emitted('add')).toBeUndefined()
    expect(card.find('input').exists()).toBe(false)
  })

  it('adds nothing for an item it holds', async () => {
    const { card, type } = createCard()

    const field = await type('templates')
    await field.trigger('keydown', { key: 'Enter' })

    expect(card.emitted('add')).toBeUndefined()
  })

  it('removes the item whose button is pressed', async () => {
    const { card, press } = createCard()

    await press('Remove archive/old')

    expect(card.emitted('remove')).toStrictEqual([['archive/old']])
  })

  it('offers Reset only while the list differs from its default', async () => {
    const { card, press } = createCard()
    const reset = 'Reset Ignored folders to its default'
    expect(card.find(`button[aria-label="${reset}"]`).exists()).toBe(false)

    await card.setProps({ isChanged: true })
    await press(reset)

    expect(card.emitted('reset')).toHaveLength(1)
  })
})
