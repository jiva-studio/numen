import { mount } from '@vue/test-utils'
import { afterEach, beforeAll, describe, expect, it } from 'vitest'
import { nextTick } from 'vue'
import Palette from './Palette.vue'
import type { PaletteGroup } from '../lib/item'
import type { Keystroke } from '@numen/ui'
import { MANY } from '../fixtures/actions'

beforeAll(() => {
  Element.prototype.scrollIntoView = () => undefined
})

afterEach(() => {
  mounted?.unmount()
  mounted = null
})


/** A keystroke that triggers an item without the palette focused. */
const OPTION_1: Keystroke = { icons: ['option'], letter: '1' }

const OPEN = [{ id: 'open', text: 'Open note' }]

const BOTH = [
  { id: 'travel', text: 'Show in plex' },
  { id: 'open', text: 'Open note' },
]

const AVAILABLE_GROUPS: PaletteGroup[] = [
  {
    id: 'names',
    title: 'Names',
    items: [
      { id: 'entropy', title: 'Entropy', actions: MANY, keys: OPTION_1 },
      { id: 'enthalpy', title: 'Enthalpy', actions: OPEN },
    ],
  },
]

const SECTIONS: PaletteGroup[] = [
  {
    id: 'names',
    title: 'Names',
    items: [
      { id: 'entropy', title: 'Entropy', at: [{ start: 0, end: 3 }], actions: BOTH },
      { id: 'enthalpy', title: 'Enthalpy', actions: BOTH },
    ],
  },
  {
    id: 'text',
    title: 'Text',
    items: [
      { id: 'stuck', title: 'Not this one', isDisabled: true, actions: OPEN },
      { id: 'engine', title: 'Heat engine', detail: 'a reversible engine', actions: OPEN },
    ],
  },
]

type PaletteProps = InstanceType<typeof Palette>['$props']

let mounted: { unmount: () => void } | null = null

const mountPalette = (props: Partial<PaletteProps> = {}) => {
  const palette = mount(Palette, {
    props: { groups: SECTIONS, isOpen: true, ...props },
    attachTo: document.body,
  })
  mounted = palette
  return palette
}

const settle = async () => {
  await nextTick()
  await nextTick()
}

const getDrawnBackdrop = () => document.body.querySelector<HTMLElement>('[data-palette="ground"]')

const field = () => document.body.querySelector<HTMLInputElement>('[data-palette="field"]')

const options = () =>
  Array.from(document.body.querySelectorAll<HTMLElement>('[data-palette="list"] [role="option"]'))

const activeItem = () => document.body.querySelector<HTMLElement>('[data-here]')

const getText = (of: Element | null | undefined): string =>
  (of?.textContent ?? '').replace(/\s+/g, ' ').trim()

const getSpokenKey = (cap: Element | null | undefined): string =>
  getText(cap?.querySelector('.sr-only'))

const sheet = () => document.body.querySelector<HTMLElement>('[data-actions="panel"]')

const searchInput = () => document.body.querySelector<HTMLInputElement>('[data-actions="search"]')

const actions = () =>
  Array.from(document.body.querySelectorAll<HTMLElement>('[data-actions="list"] [role="option"]'))

const litAction = () =>
  document.body.querySelector<HTMLElement>('[data-actions="list"] [role="option"][data-here]')

const pressOn = async (on: Element | null, key: string, more: KeyboardEventInit = {}) => {
  const event = new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true, ...more })
  on?.dispatchEvent(event)
  await nextTick()
  return event
}

const press = (key: string, more: KeyboardEventInit = {}) => pressOn(field(), key, more)

const typeIn = async (into: HTMLInputElement | null, text: string) => {
  if (!into) return
  into.value = text
  into.dispatchEvent(new Event('input'))
  await nextTick()
}

describe('the action panel', () => {
  const open = async () => {
    const palette = mountPalette({ groups: AVAILABLE_GROUPS })
    await settle()
    await press('k', { ctrlKey: true })
    await settle()
    return palette
  }

  it('opens on the chord and lists everything the lit item offers', async () => {
    await open()

    expect(actions().map((row) => getText(row.querySelector('[data-actions="name"]')))).toEqual([
      'Show in plex',
      'Open note',
      'Open beside',
      'Rename',
      'Move to trash',
    ])
    expect(
      actions().map((row) => getSpokenKey(row.querySelector('[data-actions="hint"]'))),
    ).toEqual(['Return', 'Shift Return', '', '', ''])
  })

  it('opens on the same chord retained with the other key', async () => {
    mountPalette({ groups: AVAILABLE_GROUPS })
    await settle()

    await press('k', { metaKey: true })
    await settle()
    expect(sheet()).not.toBeNull()
  })

  it('opens nothing for a list with nothing to be chosen in it', async () => {
    mountPalette({ groups: [{ id: 'names', title: 'Names', items: [] }] })
    await settle()

    await press('k', { ctrlKey: true })
    await settle()
    expect(sheet()).toBeNull()
  })

  it('takes the keyboard into a field of its own', async () => {
    await open()
    expect(document.activeElement).toBe(searchInput())
  })

  it('is a second list, and takes the active one from the list underneath', async () => {
    await open()

    expect(field()?.getAttribute('aria-activedescendant')).toBeNull()
    expect(searchInput()?.getAttribute('aria-activedescendant')).toBe(actions()[0]?.id)
    expect(searchInput()?.getAttribute('aria-controls')).toBe(
      document.body.querySelector('[data-actions="list"]')?.id,
    )
    expect(actions()[0]?.getAttribute('aria-selected')).toBe('true')
    expect(actions()[1]?.getAttribute('aria-selected')).toBe('false')
  })

  it('walks its own list, and leaves the list underneath where it was', async () => {
    await open()

    await pressOn(searchInput(), 'ArrowDown')
    expect(litAction()?.textContent).toContain('Open note')
    expect(activeItem()?.textContent).toContain('Entropy')

    await pressOn(searchInput(), 'ArrowUp')
    await pressOn(searchInput(), 'ArrowUp')
    expect(litAction()?.textContent).toContain('Move to trash')
  })

  it('keeps to the actions the words in its field name', async () => {
    await open()

    await typeIn(searchInput(), 'open')
    expect(actions().map((row) => getText(row.querySelector('[data-actions="name"]')))).toEqual([
      'Open note',
      'Open beside',
    ])
    expect(litAction()?.textContent).toContain('Open note')

    await typeIn(searchInput(), 'nowhere')
    expect(actions()).toHaveLength(0)
    expect(document.body.querySelector('[data-actions="silence"]')).not.toBeNull()
  })

  it('runs the action it is on and puts itself away', async () => {
    const palette = await open()

    await typeIn(searchInput(), 'trash')
    await pressOn(searchInput(), 'Enter')
    await settle()

    expect(palette.emitted('choose')?.at(-1)).toEqual(['entropy', 'remove'])
    expect(sheet()).toBeNull()
    expect(document.activeElement).toBe(field())
  })

  it('lights the action a pointer that has moved is over', async () => {
    await open()

    actions()[2]?.dispatchEvent(
      new PointerEvent('pointermove', { bubbles: true, clientX: 80, clientY: 80 }),
    )
    await nextTick()

    expect(litAction()?.textContent).toContain('Open beside')
  })

  it('runs the action a press lands on', async () => {
    const palette = await open()

    actions()[3]?.dispatchEvent(new MouseEvent('click', { bubbles: true }))
    await settle()

    expect(palette.emitted('choose')?.at(-1)).toEqual(['entropy', 'rename'])
    expect(sheet()).toBeNull()
  })

  it('closes on Escape and leaves the palette open', async () => {
    const palette = await open()

    await pressOn(searchInput(), 'Escape')
    await settle()

    expect(palette.emitted('dismiss')).toBeUndefined()
    expect(getDrawnBackdrop()).not.toBeNull()
    expect(sheet()).toBeNull()
    expect(document.activeElement).toBe(field())
  })

  it('closes on the chord that opened it', async () => {
    await open()

    await pressOn(searchInput(), 'k', { ctrlKey: true })
    await settle()
    expect(sheet()).toBeNull()
  })

  it('closes on a press anywhere but on itself', async () => {
    await open()

    document.body
      .querySelector('[data-palette="list"]')
      ?.dispatchEvent(new PointerEvent('pointerdown', { bubbles: true }))
    await settle()

    expect(sheet()).toBeNull()
  })

  it('keeps the item it is about while a pointer crosses the list', async () => {
    await open()

    options()[1]?.dispatchEvent(
      new PointerEvent('pointermove', { bubbles: true, clientX: 40, clientY: 40 }),
    )
    await nextTick()

    expect(activeItem()?.textContent).toContain('Entropy')
    expect(actions()).toHaveLength(5)
  })

  it('dismisses when target item has no actions', async () => {
    const palette = await open()

    await palette.setProps({ groups: [{ id: 'names', title: 'Names', items: [] }] })
    await settle()

    expect(sheet()).toBeNull()
  })

  it('goes when the palette closes, and does not return with it', async () => {
    const palette = await open()

    await palette.setProps({ isOpen: false })
    await settle()
    await palette.setProps({ isOpen: true })
    await settle()

    expect(sheet()).toBeNull()
  })

  it('stays on the action it is on when the list is offered again', async () => {
    const palette = await open()
    await pressOn(searchInput(), 'ArrowDown')
    await pressOn(searchInput(), 'ArrowDown')
    expect(litAction()?.textContent).toContain('Open beside')

    // The same groups as arrays of their own, as a caller builds them from
    // window state.
    await palette.setProps({
      groups: [
        {
          id: 'names',
          title: 'Names',
          items: [
            {
              id: 'entropy',
              title: 'Entropy',
              actions: MANY.map((one) => ({ ...one })),
              keys: OPTION_1,
            },
            { id: 'enthalpy', title: 'Enthalpy', actions: OPEN },
          ],
        },
      ],
    })
    await settle()

    expect(litAction()?.textContent).toContain('Open beside')
  })

  it('relies on the first action left when the one it was on is gone', async () => {
    const palette = await open()
    await pressOn(searchInput(), 'ArrowDown')
    expect(litAction()?.textContent).toContain('Open note')

    await palette.setProps({
      groups: [
        {
          id: 'names',
          title: 'Names',
          items: [
            { id: 'entropy', title: 'Entropy', actions: [{ id: 'travel', text: 'Show in plex' }] },
          ],
        },
      ],
    })
    await settle()

    expect(litAction()?.textContent).toContain('Show in plex')
  })

  it('goes on a press on the ground, and the palette keeps its position', async () => {
    const palette = await open()

    getDrawnBackdrop()?.dispatchEvent(new PointerEvent('pointerdown', { bubbles: true }))
    await settle()

    expect(sheet()).toBeNull()
    expect(getDrawnBackdrop()).not.toBeNull()
    expect(palette.emitted('dismiss')).toBeUndefined()
  })

  it('keeps the keyboard in its own field on Tab', async () => {
    await open()

    const event = await pressOn(searchInput(), 'Tab')
    expect(event.defaultPrevented).toBe(true)
  })
})

describe('the chord that opens the action panel', () => {
  it('is left to whoever else answers it when nothing is lit', async () => {
    mountPalette({ groups: [{ id: 'names', title: 'Names', items: [] }] })
    await settle()

    const event = await press('k', { ctrlKey: true })

    expect(sheet()).toBeNull()
    expect(event.defaultPrevented).toBe(false)
  })

  it('is taken when there is something lit to act on', async () => {
    mountPalette({ groups: AVAILABLE_GROUPS })
    await settle()

    const event = await press('k', { ctrlKey: true })

    expect(sheet()).not.toBeNull()
    expect(event.defaultPrevented).toBe(true)
  })
})

describe('the keyboard while the palette remains', () => {
  it('stays in the field on Tab', async () => {
    mountPalette({ groups: AVAILABLE_GROUPS })
    await settle()

    const event = await press('Tab')

    expect(event.defaultPrevented).toBe(true)
  })
})

describe('what the action panel is called', () => {
  it('is returned by whoever offers it', async () => {
    mountPalette({
      groups: AVAILABLE_GROUPS,
      words: {
        actions: {
          name: 'What you can do',
          placeholder: 'Look for something',
          silence: 'Nothing like that here',
        },
      },
    })
    await settle()
    await press('k', { ctrlKey: true })
    await settle()

    expect(sheet()?.getAttribute('aria-label')).toBe('What you can do')
    expect(searchInput()?.getAttribute('aria-label')).toBe('Look for something')
    expect(searchInput()?.placeholder).toBe('Look for something')
    expect(document.body.querySelector('[data-palette="more"]')?.textContent).toContain(
      'What you can do',
    )

    await typeIn(searchInput(), 'zzz')
    expect(document.body.querySelector('[data-actions="silence"]')?.textContent?.trim()).toBe(
      'Nothing like that here',
    )
  })
})

describe('a heading over the field', () => {
  it('draws it above the field, outside the list, and names the field with it', async () => {
    mountPalette({ groups: AVAILABLE_GROUPS, words: { heading: 'New name' } })
    await settle()

    const heading = document.body.querySelector('[data-palette="heading"]')
    expect(heading?.textContent?.trim()).toBe('New name')
    expect(heading?.closest('[role="listbox"]')).toBeNull()
    expect(field()?.getAttribute('aria-labelledby')).toBe(heading?.id)
    expect(field()?.hasAttribute('aria-label')).toBe(false)
  })

  it('draws no title row for an untitled group', async () => {
    mountPalette({ groups: [{ ...AVAILABLE_GROUPS[0]!, title: '' }] })
    await settle()

    expect(document.body.querySelector('[data-palette="title"]')).toBeNull()
    expect(document.body.querySelector('[role="group"]')?.hasAttribute('aria-labelledby')).toBe(
      false,
    )
  })

  it('reads it out through the announcement', async () => {
    mountPalette({ groups: [], words: { heading: 'New name' } })
    await settle()

    expect(document.body.querySelector('[data-palette="announcement"]')?.textContent).toBe(
      'New name',
    )
  })

  it('draws nothing and keeps the field named without one', async () => {
    mountPalette({ groups: AVAILABLE_GROUPS })
    await settle()

    expect(document.body.querySelector('[data-palette="heading"]')).toBeNull()
    expect(field()?.hasAttribute('aria-labelledby')).toBe(false)
    expect(field()?.getAttribute('aria-label')).toBe('Palette')
  })
})

describe('one step of several', () => {
  it('says which step the field is on, and says it describes the field', async () => {
    mountPalette({ groups: AVAILABLE_GROUPS, words: { crumb: 'New name for «Entropy»' } })
    await settle()

    const crumb = document.body.querySelector('[data-palette="crumb"]')
    expect(crumb?.textContent).toBe('New name for «Entropy»')
    expect(field()?.getAttribute('aria-describedby')).toBe(crumb?.id)
  })

  it('draws no chip and describes the field with nothing without one', async () => {
    mountPalette({ groups: AVAILABLE_GROUPS })
    await settle()

    expect(document.body.querySelector('[data-palette="crumb"]')).toBeNull()
    expect(field()?.getAttribute('aria-describedby')).toBeNull()
  })

  it('takes the keyboard back and selects what remains there when the step changes', async () => {
    const palette = mountPalette({ groups: AVAILABLE_GROUPS, step: 'find' })
    await settle()

    await palette.setProps({ step: 'rename', modelValue: 'Entropy' })
    await settle()

    expect(document.activeElement).toBe(field())
    expect(field()?.value).toBe('Entropy')
    expect(field()?.selectionStart).toBe(0)
    expect(field()?.selectionEnd).toBe('Entropy'.length)
  })

  it('puts the action panel away when the step changes', async () => {
    const palette = mountPalette({ groups: AVAILABLE_GROUPS, step: 'find' })
    await settle()
    await press('k', { ctrlKey: true })
    await settle()

    await palette.setProps({ step: 'rename' })
    await settle()

    expect(sheet()).toBeNull()
  })

  it('asks for the step before on Backspace in an empty field', async () => {
    const palette = mountPalette({ groups: AVAILABLE_GROUPS })
    await settle()

    await press('Backspace')
    expect(palette.emitted('back')).toHaveLength(1)
  })

  it('asks for nothing on Backspace while something is typed', async () => {
    const palette = mountPalette({ groups: AVAILABLE_GROUPS, modelValue: 'ent' })
    await settle()

    await press('Backspace')
    expect(palette.emitted('back')).toBeUndefined()
  })

  it('asks for nothing on Backspace in the action panel', async () => {
    const palette = mountPalette({ groups: AVAILABLE_GROUPS })
    await settle()
    await press('k', { ctrlKey: true })
    await settle()

    await pressOn(searchInput(), 'Backspace')
    expect(palette.emitted('back')).toBeUndefined()
  })
})

describe('the busy mark of the field', () => {
  const field = () => document.body.querySelector('[data-palette="field"]')
  const busy = () => document.body.querySelector('[data-palette="busy"]')

  it('draws a spinner in the row of the field while busy', async () => {
    mountPalette({ isBusy: true })
    await settle()

    expect(busy()).not.toBeNull()
    expect(field()?.getAttribute('aria-busy')).toBe('true')
  })

  it('draws no spinner and no busy mark when not busy', async () => {
    mountPalette()
    await settle()

    expect(busy()).toBeNull()
    expect(field()?.hasAttribute('aria-busy')).toBe(false)
  })

  it('removes the spinner once busy turns off', async () => {
    const palette = mountPalette({ isBusy: true })
    await settle()

    await palette.setProps({ isBusy: false })
    await settle()

    expect(busy()).toBeNull()
  })
})

describe('a line of text', () => {
  it('emits the typed text on Enter when no row can be chosen', async () => {
    const palette = mountPalette({ groups: [], modelValue: 'Kickoff' })
    await settle()

    await press('Enter')

    expect(palette.emitted('submit')).toEqual([['Kickoff']])
    expect(palette.emitted('choose')).toBeUndefined()
  })

  it('chooses the lit row on Enter and submits nothing', async () => {
    const palette = mountPalette()
    await settle()

    await press('Enter')

    expect(palette.emitted('choose')).toHaveLength(1)
    expect(palette.emitted('submit')).toBeUndefined()
  })
})
