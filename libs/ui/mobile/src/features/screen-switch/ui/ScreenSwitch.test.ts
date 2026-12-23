import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import { SCREENS } from '../fixtures/screens'
import ScreenSwitch from './ScreenSwitch.vue'

const mountSwitch = (modelValue = 'list', isSwipeable = true) =>
  mount(ScreenSwitch, {
    props: { screens: SCREENS, modelValue, isSwipeable },
    slots: { map: '<p>Map</p>', list: '<p>List</p>', chats: '<p>Chats</p>' },
  })

const getScreen = (switcher: ReturnType<typeof mountSwitch>, label: string) =>
  switcher.get(`section[aria-label="${label}"]`)

const swipe = async (switcher: ReturnType<typeof mountSwitch>, dx: number, dy = 0) => {
  await switcher.trigger('pointerdown', { clientX: 200, clientY: 300 })
  await switcher.trigger('pointerup', { clientX: 200 + dx, clientY: 300 + dy })
}

describe('a row of screens', () => {
  it('keeps every screen but the one in force out of reach', () => {
    const switcher = mountSwitch('list')
    expect(getScreen(switcher, 'List').attributes('inert')).toBeUndefined()
    expect(getScreen(switcher, 'Map').attributes('inert')).toBeDefined()
    expect(getScreen(switcher, 'Chats').attributes('aria-hidden')).toBe('true')
  })

  it('shows the screen in force without motion before anything moves', () => {
    expect(getScreen(mountSwitch('list'), 'List').classes()).toContain('screen-switch--shown')
  })

  it('brings a later screen in from the right and sends the other out to the left', async () => {
    const switcher = mountSwitch('map')
    await switcher.setProps({ modelValue: 'chats' })
    expect(getScreen(switcher, 'Chats').classes()).toContain('screen-switch--in-right')
    expect(getScreen(switcher, 'Map').classes()).toContain('screen-switch--out-left')
    expect(getScreen(switcher, 'Chats').attributes('inert')).toBeUndefined()
  })

  it('takes the new motion on the next switch and keeps the original panels', async () => {
    const switcher = mountSwitch('map')
    const map = getScreen(switcher, 'Map').element
    map.scrollTop = 48
    await switcher.setProps({ motion: 'standard', modelValue: 'list' })
    expect(switcher.classes()).toContain('screen-switch--standard')

    await switcher.setProps({ motion: 'simple' })
    expect(switcher.classes()).toContain('screen-switch--standard')
    await switcher.setProps({ modelValue: 'map' })

    expect(switcher.classes()).toContain('screen-switch--simple')
    expect(getScreen(switcher, 'Map').element).toBe(map)
    expect(map.scrollTop).toBe(48)
  })

  it('goes to the next screen on a swipe to the left', async () => {
    const switcher = mountSwitch('list')
    await swipe(switcher, -100)
    expect(switcher.emitted('update:modelValue')).toEqual([['chats']])
  })

  it('goes to the screen before on a swipe to the right', async () => {
    const switcher = mountSwitch('list')
    await swipe(switcher, 100)
    expect(switcher.emitted('update:modelValue')).toEqual([['map']])
  })

  it('goes nowhere when the browser takes the pointer away before it is lifted', async () => {
    const switcher = mountSwitch('list')
    await switcher.trigger('pointerdown', { clientX: 200, clientY: 300 })
    await switcher.trigger('pointercancel')
    await switcher.trigger('pointerup', { clientX: 100, clientY: 300 })
    expect(switcher.emitted('update:modelValue')).toBeUndefined()
  })

  describe('when a pointer is captured during a swipe', () => {
    const swipeWithCapture = (capturedBy: 'start' | 'parent') => {
      const switcher = mount(ScreenSwitch, {
        props: { screens: SCREENS, modelValue: 'list' },
        slots: { list: '<div class="host"></div>' },
        attachTo: document.body,
      })
      const root = switcher.get('.host').element.attachShadow({ mode: 'open' })
      const parent = root.appendChild(document.createElement('div'))
      const child = parent.appendChild(document.createElement('button'))
      const send = (target: Element, type: string, clientX: number) =>
        target.dispatchEvent(
          new MouseEvent(type, { bubbles: true, composed: true, clientX, clientY: 300 }),
        )
      send(child, 'pointerdown', 200)
      const target = capturedBy === 'start' ? child : parent
      send(target, 'gotpointercapture', 200)
      send(target, 'pointerup', 100)
      const emitted = switcher.emitted('update:modelValue')
      switcher.unmount()
      return emitted
    }

    it('goes nowhere when another element captures it', () => {
      expect(swipeWithCapture('parent')).toBeUndefined()
    })

    it('goes to the next screen when the element it starts on captures it', () => {
      expect(swipeWithCapture('start')).toEqual([['chats']])
    })
  })

  it('goes nowhere past an end, on a short swipe, on a swipe down, or when swiping is off', async () => {
    const atEnd = mountSwitch('chats')
    await swipe(atEnd, -100)
    const short = mountSwitch('list')
    await swipe(short, -30)
    const down = mountSwitch('list')
    await swipe(down, -80, 200)
    const off = mountSwitch('list', false)
    await swipe(off, -100)
    for (const one of [atEnd, short, down, off])
      expect(one.emitted('update:modelValue')).toBeUndefined()
  })
})
