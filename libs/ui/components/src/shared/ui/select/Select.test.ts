/**
 * The select's label, the options it opens, and the value it emits.
 *
 * The options are rendered at the end of the document, so the tests query the
 * document. A control that a pointer can open but a keyboard cannot is not
 * accessible.
 */
import { mount } from '@vue/test-utils'
import { afterEach, describe, expect, it } from 'vitest'
import { nextTick } from 'vue'
import Select from './Select.vue'
import { Menu } from '../menu'

const CHOICES = [
  { id: 'small', text: 'Small' },
  { id: 'medium', text: 'Medium' },
  { id: 'large', text: 'Large' },
]

type SelectProps = InstanceType<typeof Select>['$props']

let mounted: { unmount: () => void } | null = null

const mountSelect = (props: Partial<SelectProps> = {}) => {
  const control = mount(Select, {
    props: {
      choices: CHOICES,
      modelValue: 'small',
      name: 'Choices',
      searchName: 'Search',
      emptyText: 'Nothing to choose',
      customNote: 'Use custom value',
      ...props,
    },
    attachTo: document.body,
  })
  mounted = control
  return control
}

afterEach(() => {
  mounted?.unmount()
  mounted = null
})

const settle = async () => {
  await nextTick()
  await nextTick()
}

const line = (control: ReturnType<typeof mountSelect>) => control.get('button[data-slot="select"]')
const rows = () => Array.from(document.body.querySelectorAll<HTMLElement>('.menu__item'))
const words = () => rows().map((one) => one.querySelector('.menu__text')?.textContent?.trim())
const groups = () =>
  Array.from(document.body.querySelectorAll<HTMLElement>('.menu__group-name')).map((one) =>
    one.textContent?.trim(),
  )

const getEmittedEvents = (control: ReturnType<typeof mountSelect>): readonly unknown[] =>
  (control.emitted('update:modelValue') ?? []).map((response) => (response as unknown[])[0])

const openSelect = async (control: ReturnType<typeof mountSelect>) => {
  await line(control).trigger('click')
  await settle()
}

describe('the line at rest', () => {
  it('says what is in force', () => {
    expect(line(mountSelect({ modelValue: 'medium' })).text()).toContain('Medium')
  })

  it('says the value itself where it is none of the choices', () => {
    expect(line(mountSelect({ modelValue: 'enormous' })).text()).toContain('enormous')
    expect(getEmittedEvents(mountSelect({ modelValue: 'enormous' }))).toStrictEqual([])
  })

  it('says the stand-in where nothing is in force', () => {
    const control = mountSelect({ modelValue: '', placeholder: 'Nothing' })
    expect(line(control).text()).toContain('Nothing')
  })

  it('draws the mark itself, and opens nothing until it is requested', () => {
    const control = mountSelect()
    expect(control.find('.select__mark').exists()).toBe(true)
    expect(line(control).attributes('aria-expanded')).toBe('false')
    expect(rows()).toHaveLength(0)
  })

  it('is not opened while it cannot be turned', async () => {
    const control = mountSelect({ isDisabled: true })
    expect(line(control).attributes('disabled')).toBeDefined()
    await openSelect(control)
    expect(rows()).toHaveLength(0)
    expect(control.emitted('open')).toBeUndefined()
  })

  it('answers to the label that names it', () => {
    const control = mountSelect({ id: 'settings-size' } as Partial<SelectProps>)
    expect(line(control).attributes('id')).toBe('settings-size')
  })
})

describe('the choices offered', () => {
  it('tell the caller each time they are drawn', async () => {
    const control = mountSelect()
    await openSelect(control)
    await openSelect(control)
    await openSelect(control)
    expect(control.emitted('open')).toHaveLength(2)
  })

  it('are drawn in the order they were given', async () => {
    const control = mountSelect()
    await openSelect(control)
    expect(words()).toStrictEqual(['Small', 'Medium', 'Large'])
  })

  it('stand on the groups they name, in the runs they arrive in', async () => {
    const control = mountSelect({
      choices: [
        { id: 'numen', text: 'numen', group: 'Ships with numen' },
        { id: 'sea', text: 'sea', group: 'Yours' },
      ],
      modelValue: 'numen',
    })
    await openSelect(control)
    expect(groups()).toStrictEqual(['Ships with numen', 'Yours'])
  })

  it('stand on no group where they name none', async () => {
    await openSelect(mountSelect())
    expect(groups()).toStrictEqual([])
  })

  it('carry the second line a choice was given', async () => {
    const control = mountSelect({
      choices: [{ id: 'small', text: 'Small', detail: 'somewhere/small.onnx' }],
      modelValue: 'small',
    })
    await openSelect(control)
    expect(document.body.querySelector('.menu__detail')?.textContent?.trim()).toBe(
      'somewhere/small.onnx',
    )
  })

  it('say so where there are none', async () => {
    const control = mountSelect({ choices: [], modelValue: '' })
    await openSelect(control)
    expect(document.body.querySelector('.menu__silence')?.textContent?.trim()).toBe(
      'Nothing to choose',
    )
  })
})

describe('choosing', () => {
  it('returns the identifier it was given', async () => {
    const control = mountSelect()
    await openSelect(control)
    rows()[2]!.click()
    await nextTick()
    expect(getEmittedEvents(control)).toStrictEqual(['large'])
  })

  it('passes nothing back where the choices were put away untouched', async () => {
    const control = mountSelect()
    await openSelect(control)
    document.dispatchEvent(new Event('scroll', { bubbles: true }))
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }))
    await nextTick()
    expect(getEmittedEvents(control)).toStrictEqual([])
    expect(line(control).attributes('aria-expanded')).toBe('false')
  })
})

describe('the keyboard', () => {
  it('opens the choices standing on the one in force', async () => {
    const control = mountSelect({ modelValue: 'medium' })
    await line(control).trigger('keydown', { key: 'ArrowDown' })
    await settle()
    expect(document.activeElement).toBe(rows()[1])
  })

  it('walks the choices with the arrows', async () => {
    const control = mountSelect({ modelValue: 'small' })
    await line(control).trigger('keydown', { key: 'ArrowDown' })
    await settle()
    rows()[0]!.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowDown', bubbles: true }))
    await nextTick()
    expect(document.activeElement).toBe(rows()[1])
  })

  it('jumps to the choice a letter begins', async () => {
    const control = mountSelect({ modelValue: 'small' })
    await line(control).trigger('keydown', { key: 'ArrowUp' })
    await settle()
    rows()[0]!.dispatchEvent(new KeyboardEvent('keydown', { key: 'l', bubbles: true }))
    await nextTick()
    expect(document.activeElement).toBe(rows()[2])
  })

  it('gives the keyboard back to the line it was opened from', async () => {
    const control = mountSelect()
    await openSelect(control)
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }))
    await nextTick()
    expect(document.activeElement).toBe(line(control).element)
  })
})

describe('how wide the choices are drawn', () => {
  it('receive how wide the line asking for them is', async () => {
    const control = mountSelect()
    // jsdom measures nothing, so the width is the one the box reports.
    line(control).element.getBoundingClientRect = () =>
      ({ left: 0, bottom: 32, width: 288 }) as DOMRect
    await openSelect(control)

    expect(control.findComponent(Menu).props('asking')).toBe(288)
  })

  it('stand a few pixels under the line asking for them, not against it', async () => {
    const control = mountSelect()
    line(control).element.getBoundingClientRect = () =>
      ({ left: 10, bottom: 32, width: 288 }) as DOMRect
    await openSelect(control)

    expect(control.findComponent(Menu).props('at')).toStrictEqual({ x: 10, y: 36 })
  })
})

describe('searching the choices', () => {
  const getSearch = () =>
    document.body.querySelector<HTMLInputElement>('[data-numen-searchable-list] input')
  const getOptions = () =>
    Array.from(document.body.querySelectorAll<HTMLElement>('[role="option"]'))
  const type = async (value: string) => {
    const search = getSearch()!
    search.value = value
    search.dispatchEvent(new Event('input'))
    await nextTick()
  }

  it('carries no search line unless it is requested for', async () => {
    const control = mountSelect()
    await openSelect(control)
    expect(getSearch()).toBeNull()
  })

  it('leaves the choices that name the words typed, and returns the one chosen', async () => {
    const control = mountSelect({ isSearchable: true })
    await openSelect(control)
    await type('lar')
    expect(getOptions().map((one) => one.textContent?.trim())).toStrictEqual(['Large'])
    getOptions()[0]!.click()
    await nextTick()
    expect(control.emitted('update:modelValue')).toStrictEqual([['large']])
  })

  it('offers a custom value when canEnterCustom is enabled and the query names no choice', async () => {
    const control = mountSelect({ isSearchable: true, canEnterCustom: true })
    await openSelect(control)
    await type('custom/model-v1')
    expect(getOptions().map((one) => one.textContent?.replace(/\s+/g, ' ').trim())).toStrictEqual([
      'custom/model-v1Use custom value',
    ])
    getSearch()!.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true }))
    await nextTick()
    expect(control.emitted('update:modelValue')).toStrictEqual([['custom/model-v1']])
  })

  it('offers no custom value where the query names a choice', async () => {
    const control = mountSelect({ isSearchable: true, canEnterCustom: true })
    await openSelect(control)
    await type('med')
    expect(getOptions().map((one) => one.textContent?.trim())).toStrictEqual(['Medium'])
  })
})

describe('the value written on the line', () => {
  it('is kept to one line without a native title attribute', () => {
    const control = mountSelect({
      choices: [{ id: 'long', text: 'Helper of the panel (Grove Press) with a long tail' }],
      modelValue: 'long',
    })
    const readingElement = control.get('.select__reading')
    expect(readingElement.text()).toBe('Helper of the panel (Grove Press) with a long tail')
    expect(readingElement.attributes('title')).toBeUndefined()
  })
})

describe('what a caller reaches the line by', () => {
  it('exposes the element and focuses it on focus()', () => {
    const control = mountSelect()
    expect(control.vm.element).toBe(control.get('button').element)
    control.vm.focus()
    expect(document.activeElement).toBe(control.get('button').element)
  })
})

describe('a choice that is disabled', () => {
  it('is drawn disabled and is not chosen', async () => {
    const control = mountSelect({
      choices: [CHOICES[0]!, { ...CHOICES[1]!, isDisabled: true }],
    })
    await openSelect(control)

    const disabled = rows()[1] as HTMLButtonElement
    expect(disabled.disabled).toBe(true)
    disabled.click()
    await settle()
    expect(getEmittedEvents(control)).toStrictEqual([])
  })
})
