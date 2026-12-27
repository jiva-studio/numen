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

const field = () => document.body.querySelector<HTMLInputElement>('[data-palette="field"]')

const options = () =>
  Array.from(document.body.querySelectorAll<HTMLElement>('[data-palette="list"] [role="option"]'))

const activeItem = () => document.body.querySelector<HTMLElement>('[data-here]')

const keys = () => Array.from(document.body.querySelectorAll<HTMLElement>('[data-palette="key"]'))

const getText = (of: Element | null | undefined): string =>
  (of?.textContent ?? '').replace(/\s+/g, ' ').trim()

const getSpokenKey = (cap: Element | null | undefined): string =>
  getText(cap?.querySelector('.sr-only'))

const getMarks = (cap: Element | null | undefined): readonly string[] =>
  Array.from(cap?.querySelectorAll('svg') ?? []).map(
    (mark) =>
      /(?:^|\s)lucide-([a-z-]+?)(?:-icon)?(?:\s|$)/.exec(mark.getAttribute('class') ?? '')?.[1] ??
      '',
  )

const pressOn = async (on: Element | null, key: string, more: KeyboardEventInit = {}) => {
  const event = new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true, ...more })
  on?.dispatchEvent(event)
  await nextTick()
  return event
}

const press = (key: string, more: KeyboardEventInit = {}) => pressOn(field(), key, more)

describe('a group arriving while it is being read', () => {
  it('keeps the keyboard on the item it was on', async () => {
    const palette = mountPalette({ groups: [SECTIONS[1]!] })
    await settle()
    expect(activeItem()?.textContent).toContain('Heat engine')

    await palette.setProps({ groups: SECTIONS })
    await settle()

    expect(activeItem()?.textContent).toContain('Heat engine')
    expect(options()).toHaveLength(4)
  })

  it('passes the keyboard to the first item when the one it was on is gone', async () => {
    const palette = mountPalette()
    await settle()
    await press('ArrowDown')
    expect(activeItem()?.textContent).toContain('Enthalpy')

    await palette.setProps({ groups: [SECTIONS[1]!] })
    await settle()

    expect(activeItem()?.textContent).toContain('Heat engine')
  })

  it('lights the first answer to a fresh question, however many have gone before', async () => {
    const palette = mountPalette()
    await settle()
    await press('ArrowDown')

    // The user types a query, then the answers to it arrive. The list keeps the
    // results of the previous query until each group lands.
    await palette.setProps({ modelValue: 'heat' })
    await settle()
    await palette.setProps({ groups: [SECTIONS[1]!] })
    await settle()

    expect(activeItem()?.textContent).toContain('Heat engine')
    expect(field()?.getAttribute('aria-activedescendant')).not.toBeNull()
  })

  it('leaves what a person lit where it is when another group lands', async () => {
    const palette = mountPalette({ groups: [SECTIONS[1]!] })
    await settle()
    await press('ArrowDown')
    const moved = activeItem()?.textContent

    await palette.setProps({ groups: SECTIONS })
    await settle()

    expect(activeItem()?.textContent).toBe(moved)
  })
})

describe('what a group says about itself', () => {
  const groups = () => Array.from(document.body.querySelectorAll<HTMLElement>('[role="group"]'))

  it('draws a line under a group that is still filling, and marks the group busy', async () => {
    mountPalette({
      groups: [{ id: 'meaning', title: 'Meaning', items: [], isWorking: true }],
    })
    await settle()

    expect(document.body.querySelector('.spinner')).not.toBeNull()
    expect(groups()[0]?.getAttribute('aria-busy')).toBe('true')
  })

  it('draws no line and marks nothing busy where nothing is filling', async () => {
    mountPalette()
    await settle()

    expect(document.body.querySelector('.spinner')).toBeNull()
    expect(groups().some((group) => group.hasAttribute('aria-busy'))).toBe(false)
  })

  it('leaves the line out of what a screen reader reads, since the group says it', async () => {
    mountPalette({
      groups: [{ id: 'meaning', title: 'Meaning', items: [], isWorking: true }],
    })
    await settle()

    expect(document.body.querySelector('.spinner')?.getAttribute('aria-hidden')).toBe('true')
  })

  it("says a group returned nothing, in the group's own words", async () => {
    mountPalette({
      groups: [{ id: 'meaning', title: 'Meaning', items: [], silence: 'No model is set' }],
    })
    await settle()
    expect(document.body.querySelector('[data-palette="silence"]')?.textContent).toContain(
      'No model is set',
    )
  })

  it('draws a group that answered with nothing nowhere', async () => {
    mountPalette({
      groups: [SECTIONS[0]!, { id: 'meaning', title: 'Meaning', items: [] }],
    })
    await settle()

    expect(groups()).toHaveLength(1)
    expect(document.body.querySelector('[data-palette="silence"]')).toBeNull()
  })

  it('draws a group holding nothing while it is still working', async () => {
    mountPalette({
      groups: [{ id: 'meaning', title: 'Meaning', items: [], isWorking: true }],
    })
    await settle()

    expect(groups()).toHaveLength(1)
    expect(document.body.querySelector('[data-palette="silence"]')).toBeNull()
  })
})

describe('marking why an item is here', () => {
  it('marks the run that matched, and marks nothing where nothing did', async () => {
    mountPalette()
    await settle()

    const marked = options()[0]?.querySelectorAll('[data-hit]')
    expect(Array.from(marked ?? []).map((run) => run.textContent)).toEqual(['Ent'])
    expect(options()[1]?.querySelectorAll('[data-hit]')).toHaveLength(0)
  })

  it('draws the second line for an item that carries one, and none for one that does not', async () => {
    mountPalette()
    await settle()

    expect(options()[3]?.querySelector('[data-palette="detail"]')?.textContent).toBe(
      'a reversible engine',
    )
    expect(options()[0]?.querySelector('[data-palette="detail"]')).toBeNull()
  })
})

describe('which group remains where', () => {
  const groups = () =>
    Array.from(document.body.querySelectorAll<HTMLElement>('[data-palette="title"]')).map((group) =>
      group.textContent?.trim(),
    )

  it('draws a group that returned nothing at the foot', async () => {
    mountPalette({
      groups: [
        { id: 'names', title: 'Names', items: [], silence: 'Nothing' },
        SECTIONS[1]!,
        {
          id: 'meaning',
          title: 'Meaning',
          items: [{ id: 'chaos', title: 'Chaos', actions: OPEN }],
          isWorking: true,
        },
      ],
    })
    await settle()

    expect(groups()).toEqual(['Text', 'Meaning', 'Names'])
  })

  it('lights the first item there is, wherever its group was offered', async () => {
    mountPalette({
      groups: [{ id: 'names', title: 'Names', items: [], silence: 'Nothing' }, SECTIONS[1]!],
    })
    await settle()

    expect(activeItem()?.textContent).toContain('Heat engine')
  })

  it('brings a group back up the moment it holds something', async () => {
    const palette = mountPalette({
      groups: [{ id: 'names', title: 'Names', items: [], silence: 'Nothing' }, SECTIONS[1]!],
    })
    await settle()
    expect(groups()).toEqual(['Text', 'Names'])

    await palette.setProps({ groups: SECTIONS })
    await settle()
    expect(groups()).toEqual(['Names', 'Text'])
  })
})

describe('what the palette says about itself', () => {
  it('says the list is open only while there is one', async () => {
    const palette = mountPalette()
    await settle()
    expect(field()?.getAttribute('aria-expanded')).toBe('true')

    await palette.setProps({ groups: [] })
    await settle()
    expect(field()?.getAttribute('aria-expanded')).toBe('false')
  })

  it('gives the list groups it owns, each named by its own title', async () => {
    mountPalette()
    await settle()

    const list = document.body.querySelector('[role="listbox"]')!
    const groups = Array.from(list.querySelectorAll('[role="group"]'))
    expect(groups).toHaveLength(2)

    for (const group of groups) {
      const named = document.getElementById(group.getAttribute('aria-labelledby') ?? '')
      expect(named?.textContent).toContain(group === groups[0] ? 'Names' : 'Text')
    }
  })

  it('draws no title row for an untitled group', async () => {
    mountPalette({ groups: [{ ...SECTIONS[0]!, title: '' }] })
    await settle()

    expect(document.body.querySelector('[data-palette="title"]')).toBeNull()
    expect(document.body.querySelector('[role="group"]')?.hasAttribute('aria-labelledby')).toBe(
      false,
    )
  })

  it('passes a pointer over an item that cannot be chosen', async () => {
    mountPalette()
    await settle()

    const off = options()[2]!
    expect(off.textContent).toContain('Not this one')

    off.dispatchEvent(new PointerEvent('pointermove', { bubbles: true, clientX: 40, clientY: 40 }))
    await nextTick()

    expect(off.getAttribute('data-here')).toBeNull()
    expect(activeItem()?.textContent).toContain('Entropy')
  })
})

describe('item with multiple actions', () => {
  it('says at the foot only what a key reaches, and where the rest are', async () => {
    mountPalette({ groups: AVAILABLE_GROUPS })
    await settle()

    expect(keys().map(getText)).toEqual(['Return Show in plex', 'Shift Return Open note'])
    expect(document.body.querySelector('[data-palette="more"]')?.textContent).toContain('Actions')
  })

  it('reaches the first two by key, and nothing past them', async () => {
    const palette = mountPalette({ groups: AVAILABLE_GROUPS })
    await settle()

    await press('Enter')
    expect(palette.emitted('choose')?.at(-1)).toEqual(['entropy', 'travel'])

    await press('Enter', { shiftKey: true })
    expect(palette.emitted('choose')?.at(-1)).toEqual(['entropy', 'open'])
    expect(palette.emitted('choose')).toHaveLength(2)
  })

  it('writes the keystroke that reaches an item away from the palette', async () => {
    mountPalette({ groups: AVAILABLE_GROUPS })
    await settle()

    const hint = options()[0]?.querySelector('[data-palette="hint"]')
    expect(getMarks(hint)).toEqual(['option'])
    expect(getSpokenKey(hint)).toBe('Option 1')
    expect(options()[1]?.querySelector('[data-palette="hint"]')).toBeNull()
  })

  it('writes a keystroke that holds Shift on the row that names it', async () => {
    mountPalette({
      groups: [
        {
          id: 'names',
          title: 'Names',
          items: [
            {
              id: 'chat',
              title: 'Open agent chat',
              keys: { icons: ['control', 'shift'], letter: 'A' },
            },
            {
              id: 'graph',
              title: 'Open plex graph',
              keys: { icons: ['command', 'shift'], letter: 'X' },
            },
          ],
        },
      ],
    })
    await settle()

    const hints = options().map((row) => row.querySelector('[data-palette="hint"]'))
    expect(hints.map(getMarks)).toEqual([
      ['chevron-up', 'arrow-big-up'],
      ['command', 'arrow-big-up'],
    ])
    expect(hints.map(getSpokenKey)).toEqual(['Control Shift A', 'Command Shift X'])
  })
})
