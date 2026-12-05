/**
 * What the actions of a card header offer: every one is a named button, and the secondary ones are
 * also in the overflow menu.
 */
import { mount } from '@vue/test-utils'
import { KeyRound, Plus, Trash2 } from '@lucide/vue'
import { describe, expect, it } from 'vitest'
import CardActions from './CardActions.vue'
import type { CardActionItem } from './cardActionItem'

const ITEMS: readonly CardActionItem[] = [
  { id: 'words', label: 'Restore from words', icon: KeyRound },
  { id: 'create', label: 'Create', icon: Plus, isPrimary: true },
]

const mountActions = () =>
  mount(CardActions, {
    props: { items: ITEMS, moreLabel: 'More actions' },
    attachTo: document.body,
  })

describe('the card actions', () => {
  it('names every action for a button that shows only its icon', () => {
    const actions = mountActions()

    const names = actions.findAll('button').map((button) => button.attributes('aria-label'))

    expect(names).toEqual(['Restore from words', 'Create', 'More actions'])
    expect(actions.find('[title]').exists()).toBe(false)
  })

  it('shows no tooltip on an action whose label is visible', async () => {
    const actions = mountActions()

    await actions.get('button[aria-label="Create"]').trigger('mouseenter')

    expect(document.body.querySelector('[role="tooltip"]')).toBeNull()
    actions.unmount()
  })

  it('shows the label as a tooltip on an action whose label is hidden', async () => {
    const actions = mountActions()
    actions.get<HTMLElement>(
      'button[aria-label="Create"] .card-action__label',
    ).element.style.display = 'none'

    await actions.get('button[aria-label="Create"]').trigger('mouseenter')

    expect(document.body.querySelector('[role="tooltip"]')?.textContent).toBe('Create')
    actions.unmount()
  })

  it('emits the action that was pressed', async () => {
    const actions = mountActions()

    await actions.get('button[aria-label="Create"]').trigger('click')

    expect(actions.emitted('choose')).toEqual([['create']])
  })

  it('lists the secondary actions, and only them, in the overflow menu', async () => {
    const actions = mountActions()

    await actions.get('button[aria-label="More actions"]').trigger('click')

    const menu = document.body.querySelector('[role="menu"]')
    expect(menu?.textContent).toContain('Restore from words')
    expect(menu?.textContent).not.toContain('Create')
    actions.unmount()
  })

  it('draws no overflow menu where every action is primary', () => {
    const actions = mount(CardActions, {
      props: { items: [ITEMS[1]!], moreLabel: 'More actions' },
    })

    expect(actions.find('button[aria-label="More actions"]').exists()).toBe(false)
  })

  it('marks a destructive action as one in the header and in the overflow menu, and no other', async () => {
    const actions = mount(CardActions, {
      props: {
        items: [{ id: 'delete', label: 'Delete identity', icon: Trash2, isDanger: true }, ...ITEMS],
        moreLabel: 'More actions',
      },
      attachTo: document.body,
    })

    const marked = actions.findAll('button.card-action--danger')
    await actions.get('button[aria-label="More actions"]').trigger('click')
    const rows = [...document.body.querySelectorAll('[role="menuitem"].menu__item--danger')]

    expect(marked.map((one) => one.attributes('aria-label'))).toEqual(['Delete identity'])
    expect(rows.map((one) => one.textContent?.trim())).toEqual(['Delete identity'])
    actions.unmount()
  })
})

describe('an action with choices', () => {
  const MENU: readonly CardActionItem[] = [
    {
      id: 'restore',
      label: 'Restore',
      icon: KeyRound,
      choices: [
        { id: 'words', label: 'From 12 words' },
        { id: 'typed', label: 'Type sheets' },
      ],
    },
    { id: 'create', label: 'Create', icon: Plus, isPrimary: true, isLabelKept: true },
  ]

  it('opens its choices, emits the one that was picked and stays out of the overflow menu', async () => {
    const actions = mount(CardActions, {
      props: { items: MENU, moreLabel: 'More actions' },
      attachTo: document.body,
    })

    expect(actions.find('button[aria-label="More actions"]').exists()).toBe(false)
    await actions.get('button[aria-label="Restore"]').trigger('click')
    const items = [...document.body.querySelectorAll('[role="menuitem"]')]
    expect(items.map((one) => one.textContent?.trim())).toEqual(['From 12 words', 'Type sheets'])
    ;(items[1] as HTMLElement).click()
    await actions.vm.$nextTick()
    await actions.vm.$nextTick()
    expect(document.activeElement).toBe(actions.get('button[aria-label="Restore"]').element)

    expect(actions.emitted('choose')).toEqual([['typed']])
    actions.unmount()
  })

  it('reports a failure of the listener of a picked choice to the error handler of the app', async () => {
    const errors: unknown[] = []
    const actions = mount(CardActions, {
      props: { items: MENU, moreLabel: 'More actions' },
      attrs: {
        onChoose: () => {
          throw new Error('the listener failed')
        },
      },
      attachTo: document.body,
      global: { config: { errorHandler: (error: unknown) => errors.push(error) } },
    })
    await actions.get('button[aria-label="Restore"]').trigger('click')
    ;(document.body.querySelectorAll('[role="menuitem"]')[1] as HTMLElement).click()
    await actions.vm.$nextTick()
    await actions.vm.$nextTick()
    expect(errors).toHaveLength(1)
    actions.unmount()
  })
})
