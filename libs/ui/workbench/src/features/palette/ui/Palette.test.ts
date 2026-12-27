/**
 * What the palette does, not how it lays things out. The negative cases matter most:
 * a key that triggers an action no item offers, a group name the keyboard stops
 * on, and a list that moves the highlighted item while the user is aiming at it
 * all look correct in a screenshot.
 *
 * It is drawn at the end of the document, so everything here is read off the
 * document and not off the wrapper.
 */
import { mount } from '@vue/test-utils'
import { afterEach, beforeAll, describe, expect, it } from 'vitest'
import { nextTick } from 'vue'
import { isModalOpen } from '@numen/ui'
import Palette from './Palette.vue'
import type { PaletteGroup } from '../lib/item'

beforeAll(() => {
  Element.prototype.scrollIntoView = () => undefined
})

afterEach(() => {
  mounted?.unmount()
  mounted = null
})

const OPEN = [{ id: 'open', text: 'Open note' }]

const BOTH = [
  { id: 'travel', text: 'Show in plex' },
  { id: 'open', text: 'Open note' },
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

const keys = () => Array.from(document.body.querySelectorAll<HTMLElement>('[data-palette="key"]'))

const getText = (of: Element | null | undefined): string =>
  (of?.textContent ?? '').replace(/\s+/g, ' ').trim()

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

describe('being open and being closed', () => {
  it('draws nothing at all until it is opened', async () => {
    mountPalette({ isOpen: false })
    await settle()
    expect(getDrawnBackdrop()).toBeNull()
  })

  it('is a modal while it is open, and none when it is closed', async () => {
    const palette = mountPalette({ isOpen: false })
    await settle()
    expect(isModalOpen()).toBe(false)

    await palette.setProps({ isOpen: true })
    expect(isModalOpen()).toBe(true)

    await palette.setProps({ isOpen: false })
    expect(isModalOpen()).toBe(false)
  })

  it('takes the keyboard into the field, and keeps it there while walking', async () => {
    mountPalette()
    await settle()
    expect(document.activeElement).toBe(field())

    await press('ArrowDown')
    expect(document.activeElement).toBe(field())
  })

  it('gives the keyboard back to whatever opened it', async () => {
    const opener = document.createElement('button')
    document.body.append(opener)

    const palette = mountPalette({ from: opener })
    await settle()
    await palette.setProps({ isOpen: false })
    await settle()

    expect(document.activeElement).toBe(opener)
    opener.remove()
  })

  it('asks to be put away on Escape and on a press outside the panel', async () => {
    const palette = mountPalette()
    await settle()

    await press('Escape')
    expect(palette.emitted('dismiss')).toHaveLength(1)

    getDrawnBackdrop()?.dispatchEvent(new PointerEvent('pointerdown', { bubbles: true }))
    await nextTick()
    expect(palette.emitted('dismiss')).toHaveLength(2)
  })

  it('does not ask to be put away when the press was on the panel itself', async () => {
    const palette = mountPalette()
    await settle()

    document.body
      .querySelector('[data-palette="panel"]')
      ?.dispatchEvent(new PointerEvent('pointerdown', { bubbles: true }))
    await nextTick()

    expect(palette.emitted('dismiss')).toBeUndefined()
  })
})

describe('typing', () => {
  it('says what was typed and chooses nothing by it', async () => {
    const palette = mountPalette()
    await settle()

    const input = field()!
    input.value = 'ent'
    input.dispatchEvent(new Event('input'))
    await nextTick()

    expect(palette.emitted('update:modelValue')?.at(-1)).toEqual(['ent'])
    expect(palette.emitted('choose')).toBeUndefined()
  })
})

describe('walking the list', () => {
  it('opens with the first item lit', async () => {
    mountPalette()
    await settle()
    expect(activeItem()?.textContent).toContain('Entropy')
  })

  it('crosses a group and never stops on the name of one', async () => {
    mountPalette()
    await settle()

    await press('ArrowDown')
    expect(activeItem()?.textContent).toContain('Enthalpy')

    await press('ArrowDown')
    expect(activeItem()?.textContent).toContain('Heat engine')
    expect(activeItem()?.textContent).not.toContain('Not this one')
  })

  it('names what is lit to a screen reader and not focusing it', async () => {
    mountPalette()
    await settle()
    await press('ArrowDown')

    expect(field()?.getAttribute('aria-activedescendant')).toBe(options()[1]?.id)
    expect(options()[1]?.getAttribute('aria-selected')).toBe('true')
    expect(options()[0]?.getAttribute('aria-selected')).toBe('false')
  })

  it('draws an item that cannot be chosen and never lights it', async () => {
    mountPalette()
    await settle()

    expect(options()).toHaveLength(4)
    expect(options()[2]?.textContent).toContain('Not this one')

    for (const _ of options()) {
      await press('ArrowDown')
      expect(document.body.querySelector('[data-disabled][data-here]')).toBeNull()
    }
  })
})

describe('where the keyboard is standing', () => {
  /** A pointer over an item, from wherever the one before it was. */
  const passOver = async (item: Element | undefined, pos: number) => {
    item?.dispatchEvent(
      new PointerEvent('pointermove', { bubbles: true, clientX: pos, clientY: pos }),
    )
    await nextTick()
  }

  it('says the item it opens on, and every item walked to', async () => {
    const palette = mountPalette()
    await settle()
    expect(palette.emitted('light')).toEqual([['entropy']])

    await press('ArrowDown')
    await press('ArrowDown')
    expect(palette.emitted('light')).toEqual([['entropy'], ['enthalpy'], ['engine']])
  })

  it('says nothing where there is nothing to stand on', async () => {
    const palette = mountPalette({
      groups: [{ id: 'names', title: 'Names', items: [], silence: 'Search failed' }],
    })
    await settle()

    await press('ArrowDown')
    expect(palette.emitted('light')).toBeUndefined()
  })

  it('says the item a pointer that has moved is over, and nothing for one standing still', async () => {
    const palette = mountPalette()
    await settle()

    await passOver(options()[1], 40)
    expect(palette.emitted('light')?.at(-1)).toEqual(['enthalpy'])

    // The list scrolled under a pointer that never moved, and the row under it
    // is another one.
    await passOver(options()[3], 40)
    expect(palette.emitted('light')).toHaveLength(2)
  })

  it('says nothing for a row the keyboard passes over', async () => {
    const palette = mountPalette()
    await settle()

    await passOver(options()[2], 40)
    await press('ArrowDown')
    await press('ArrowDown')

    expect(palette.emitted('light')?.flat()).not.toContain('stuck')
  })

  it('says once what a fresh list settled on, and not the emptiness before it', async () => {
    const palette = mountPalette()
    await settle()

    await palette.setProps({ modelValue: 'heat', groups: [SECTIONS[1]!] })
    await settle()

    expect(palette.emitted('light')).toEqual([['entropy'], ['engine']])
  })

  it('says nothing when a group lands and what is lit keeps its position', async () => {
    const palette = mountPalette({ groups: [SECTIONS[1]!] })
    await settle()

    await palette.setProps({ groups: SECTIONS })
    await settle()

    expect(palette.emitted('light')).toEqual([['engine']])
  })

  it('relies on nothing once it is put away', async () => {
    const palette = mountPalette()
    await settle()

    await palette.setProps({ isOpen: false })
    await settle()

    expect(palette.emitted('light')?.at(-1)).toEqual([''])
  })
})

describe('choosing', () => {
  it('reaches the first action with Enter and the second with Shift', async () => {
    const palette = mountPalette()
    await settle()

    await press('Enter')
    expect(palette.emitted('choose')?.at(-1)).toEqual(['entropy', 'travel'])

    await press('Enter', { shiftKey: true })
    expect(palette.emitted('choose')?.at(-1)).toEqual(['entropy', 'open'])
  })

  it('reaches nothing with Shift when the item offers one action', async () => {
    const palette = mountPalette()
    await settle()

    await press('ArrowDown')
    await press('ArrowDown')
    expect(activeItem()?.textContent).toContain('Heat engine')

    await press('Enter', { shiftKey: true })
    expect(palette.emitted('choose')).toBeUndefined()

    await press('Enter')
    expect(palette.emitted('choose')?.at(-1)).toEqual(['engine', 'open'])
  })

  it('chooses nothing when no group holds anything', async () => {
    const palette = mountPalette({ groups: [{ id: 'names', title: 'Names', items: [] }] })
    await settle()

    await press('Enter')
    expect(palette.emitted('choose')).toBeUndefined()
  })

  it('chooses nothing by pressing an item that cannot be chosen', async () => {
    const palette = mountPalette()
    await settle()

    options()[2]?.dispatchEvent(new MouseEvent('click', { bubbles: true }))
    await nextTick()

    expect(palette.emitted('choose')).toBeUndefined()
  })

  it('says what the keys reach for the item that is lit', async () => {
    mountPalette()
    await settle()
    expect(keys().map(getText)).toEqual(['Return Show in plex', 'Shift Return Open note'])

    await press('ArrowDown')
    await press('ArrowDown')
    expect(keys().map(getText)).toEqual(['Return Open note'])
  })

  it('draws each key retained as its own mark, in the order it is retained', async () => {
    mountPalette()
    await settle()
    expect(keys().map((key) => getMarks(key.querySelector('.cap')))).toEqual([
      ['corner-down-left'],
      ['arrow-big-up', 'corner-down-left'],
    ])
  })
})

describe('a heading over the field', () => {
  it('draws it above the field, outside the list, and names the field with it', async () => {
    mountPalette({ words: { heading: 'New name' } })
    await settle()

    const heading = document.body.querySelector('[data-palette="heading"]')
    expect(heading?.textContent?.trim()).toBe('New name')
    expect(heading?.closest('[role="listbox"]')).toBeNull()
    expect(field()?.getAttribute('aria-labelledby')).toBe(heading?.id)
    expect(field()?.hasAttribute('aria-label')).toBe(false)
  })

  it('reads it out through the announcement', async () => {
    mountPalette({ groups: [], words: { heading: 'New name' } })
    await settle()

    expect(document.body.querySelector('[data-palette="announcement"]')?.textContent).toBe(
      'New name',
    )
  })

  it('draws nothing and keeps the field named without one', async () => {
    mountPalette()
    await settle()

    expect(document.body.querySelector('[data-palette="heading"]')).toBeNull()
    expect(field()?.hasAttribute('aria-labelledby')).toBe(false)
    expect(field()?.getAttribute('aria-label')).toBe('Palette')
  })
})

describe('one step of several', () => {
  it('says which step the field is on, and says it describes the field', async () => {
    mountPalette({ words: { crumb: 'New name for «Entropy»' } })
    await settle()

    const crumb = document.body.querySelector('[data-palette="crumb"]')
    expect(crumb?.textContent).toBe('New name for «Entropy»')
    expect(field()?.getAttribute('aria-describedby')).toBe(crumb?.id)
  })

  it('draws no chip and describes the field with nothing without one', async () => {
    mountPalette()
    await settle()

    expect(document.body.querySelector('[data-palette="crumb"]')).toBeNull()
    expect(field()?.getAttribute('aria-describedby')).toBeNull()
  })

  it('takes the keyboard back and selects what remains there when the step changes', async () => {
    const palette = mountPalette({ step: 'find' })
    await settle()

    await palette.setProps({ step: 'rename', modelValue: 'Entropy' })
    await settle()

    expect(document.activeElement).toBe(field())
    expect(field()?.value).toBe('Entropy')
    expect(field()?.selectionStart).toBe(0)
    expect(field()?.selectionEnd).toBe('Entropy'.length)
  })

  it('asks for the step before on Backspace in an empty field', async () => {
    const palette = mountPalette()
    await settle()

    await press('Backspace')
    expect(palette.emitted('back')).toHaveLength(1)
  })

  it('asks for nothing on Backspace while something is typed', async () => {
    const palette = mountPalette({ modelValue: 'ent' })
    await settle()

    await press('Backspace')
    expect(palette.emitted('back')).toBeUndefined()
  })
})

describe('the busy mark of the field', () => {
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
