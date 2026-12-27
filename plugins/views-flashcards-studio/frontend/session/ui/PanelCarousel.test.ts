// @vitest-environment jsdom
import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import { nextTick } from 'vue'

import PanelCarousel from './PanelCarousel.vue'
import type { PanelPlace } from '../model/carousel'

const strip = (place: PanelPlace = 'here') => {
  const one = mount(PanelCarousel, {
    // The parent handles the event by setting the prop, so the parent owns
    // the position. A strip without a listener keeps its own position.
    props: { at: place, 'onUpdate:at': () => undefined },
    slots: {
      before: '<p>the reading</p>',
      default: '<p>the card</p>',
      after: '<p>the chat</p>',
    },
  })
  const window_ = one.find('.carousel').element as HTMLElement
  Object.defineProperty(window_, 'scrollWidth', { value: 1040, configurable: true })
  Object.defineProperty(window_, 'clientWidth', { value: 600, configurable: true })
  Object.defineProperty(one.find('.carousel__here').element, 'offsetLeft', {
    value: 220,
    configurable: true,
  })
  window_.setPointerCapture = () => undefined
  // The widths are only known now, so the strip is snapped to its stop the way a
  // resize snaps it.
  window.dispatchEvent(new Event('resize'))
  return { one, window_ }
}

const hand = (kind: string, clientX: number) =>
  new MouseEvent(kind, { button: 0, clientX, bubbles: true })

const scrollStrip = async (window_: HTMLElement, to: number) => {
  window_.scrollLeft = to
  window_.dispatchEvent(new Event('scroll'))
  await nextTick()
}

describe('a card with a panel on either side of it', () => {
  it('draws all three, wherever the strip is standing', () => {
    for (const place of ['before', 'here', 'after'] as const) {
      const { one } = strip(place)
      expect(one.text()).toContain('the reading')
      expect(one.text()).toContain('the card')
      expect(one.text()).toContain('the chat')
    }
  })

  // Whichever is out of the window is reached by nothing: not the keyboard, and
  // not what reads the screen aloud.
  it('puts whichever is out of the window beyond reach', () => {
    const readText = strip('before').one
    expect(readText.find('.carousel__before').attributes('inert')).toBeUndefined()
    expect(readText.find('.carousel__here').attributes('inert')).toBeDefined()
    expect(readText.find('.carousel__after').attributes('inert')).toBeDefined()

    const card = strip('here').one
    expect(card.find('.carousel__before').attributes('inert')).toBeDefined()
    expect(card.find('.carousel__here').attributes('inert')).toBeUndefined()
    expect(card.find('.carousel__after').attributes('inert')).toBeDefined()

    const chat = strip('after').one
    expect(chat.find('.carousel__before').attributes('inert')).toBeDefined()
    expect(chat.find('.carousel__here').attributes('inert')).toBeDefined()
    expect(chat.find('.carousel__after').attributes('inert')).toBeUndefined()
  })

  // When requested by a key and not a pointer, the strip scrolls to the stop
  // with the same movement as a pointer scroll.
  it('scrolls to whichever of the three is requested for', async () => {
    const { one, window_ } = strip()

    await one.setProps({ at: 'after' })
    expect(window_.scrollLeft).toBe(440)

    await one.setProps({ at: 'before' })
    expect(window_.scrollLeft).toBe(0)

    await one.setProps({ at: 'here' })
    expect(window_.scrollLeft).toBe(220)
  })
})

describe('a hand on the strip', () => {
  it('asks for whichever it has taken the strip nearest to', async () => {
    const chat = strip()
    await scrollStrip(chat.window_, 400)
    expect(chat.one.emitted('update:at')).toEqual([['after']])

    const readText = strip()
    await scrollStrip(readText.window_, 20)
    expect(readText.one.emitted('update:at')).toEqual([['before']])

    const card = strip('before')
    await scrollStrip(card.window_, 190)
    expect(card.one.emitted('update:at')).toEqual([['here']])
  })

  // What is in the window is the window's answer, not the strip's.
  it('goes back off a panel the window did not open', async () => {
    const { one, window_ } = strip()

    window_.dispatchEvent(hand('pointerdown', 500))
    window_.dispatchEvent(hand('pointermove', 380))
    window_.dispatchEvent(hand('pointerup', 380))
    await nextTick()
    await nextTick()

    expect(one.emitted('update:at')).toEqual([['after']])
    expect(window_.scrollLeft).toBe(220)
  })
})
