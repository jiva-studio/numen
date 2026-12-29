import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import { nextTick } from 'vue'
import { createManualKeyboard } from '@/shared/fixtures/keyboard'
import { createManualTimer } from '@/shared/fixtures/timer'
import { AVATAR, VIEWS } from '../../fixtures/bar'
import { BAR_WORDS } from '../../fixtures/words'
import FloatingBar from './FloatingBar.vue'

const mountBar = (props: Record<string, unknown> = {}) =>
  mount(FloatingBar, {
    props: {
      views: VIEWS,
      avatar: AVATAR,
      words: BAR_WORDS,
      view: 'list',
      ...props,
    },
    slots: { page: '<button type="button">Back</button>' },
  })

const isReachable = (bar: ReturnType<typeof mountBar>, selector: string) =>
  bar.get(selector).element.closest('[inert]') === null

describe('a bar at rest', () => {
  it('offers the capsule, the search and the agent button, and not the page buttons', () => {
    const bar = mountBar()
    expect(isReachable(bar, 'nav')).toBe(true)
    expect(isReachable(bar, '.bar-input')).toBe(true)
    expect(isReachable(bar, '.message-field__agent')).toBe(true)
    expect(bar.get('.floating-bar__page').attributes('inert')).toBeDefined()
  })

  it('passes a change of view on', async () => {
    const bar = mountBar()
    await bar.get('[aria-label="Chats"]').trigger('click')
    expect(bar.emitted('update:view')).toEqual([['chats']])
  })

  it('passes a press of the avatar on', async () => {
    const bar = mountBar()
    await bar.get('[aria-label="Garden, switch"]').trigger('click')
    expect(bar.emitted('open-avatar')).toHaveLength(1)
  })
})

describe('a bar of a chat', () => {
  it('holds its lead button in the pinned message field, within reach', () => {
    const bar = mount(FloatingBar, {
      props: {
        views: VIEWS,
        avatar: AVATAR,
        words: BAR_WORDS,
        view: 'list',
        hasPage: true,
        isPinned: true,
      },
      slots: { lead: '<button type="button" aria-label="Back" />' },
    })
    expect(bar.findAll('[aria-label="Back"]')).toHaveLength(1)
    expect(isReachable(bar, '.message-field [aria-label="Back"]')).toBe(true)
  })
})

describe('a bar in a search', () => {
  it('puts the capsule and the agent button out of reach', () => {
    const bar = mountBar({ searching: true })
    expect(isReachable(bar, 'nav')).toBe(false)
    expect(isReachable(bar, '.message-field__agent')).toBe(false)
    expect(isReachable(bar, '.bar-input')).toBe(true)
  })
})

describe('a bar with a message open', () => {
  it('puts the capsule and the search out of reach', () => {
    const bar = mountBar({ composing: true })
    expect(isReachable(bar, 'nav')).toBe(false)
    expect(isReachable(bar, '.bar-input')).toBe(false)
  })

  it('passes a sent message on', async () => {
    const bar = mountBar({ composing: true, message: 'peas' })
    await bar.get('.message-field__agent').trigger('click')
    expect(bar.emitted('send')).toEqual([['peas']])
  })
})

describe('a bar under a page', () => {
  it('raises the page buttons and sinks the capsule and the search', () => {
    const bar = mountBar({ hasPage: true })
    expect(bar.get('.floating-bar__page').attributes('inert')).toBeUndefined()
    expect(isReachable(bar, 'nav')).toBe(false)
    expect(isReachable(bar, '.bar-input')).toBe(false)
    expect(isReachable(bar, '.message-field__agent')).toBe(true)
  })

  it('puts the page buttons out of reach while a message is open, and back after it', async () => {
    const bar = mountBar({ hasPage: true, composing: true })
    expect(bar.get('.floating-bar__page').attributes('inert')).toBeDefined()

    await bar.setProps({ composing: false })
    expect(bar.get('.floating-bar__page').attributes('inert')).toBeUndefined()
  })

  it('gives the whole bar to a pinned message field', () => {
    const bar = mountBar({ hasPage: true, isPinned: true })
    expect(bar.get('.message-field__box').attributes('inert')).toBeUndefined()
    expect(bar.find('.floating-bar__page').exists()).toBe(false)
  })
})

describe('a bar under the keyboard', () => {
  it('moves up by the keyboard inset and back down when the inset is zero', async () => {
    const keyboard = createManualKeyboard()
    const bar = mountBar({ device: { keyboard: keyboard.keyboard } })
    keyboard.raise(320)
    await nextTick()
    expect(bar.get('.floating-bar').attributes('style')).toContain('--keyboard: 320px')
    keyboard.raise(0)
    await nextTick()
    expect(bar.get('.floating-bar').attributes('style')).toContain('--keyboard: 0px')
  })
})

describe('dictation feedback', () => {
  it('passes the start and the stop of a dictation on', async () => {
    const bar = mountBar({ composing: true })
    await bar.get('[aria-label="Start dictation"]').trigger('click')
    await bar.setProps({
      device: { dictation: { isRecording: true, isFinishing: false } },
    })
    await bar.get('[aria-label="Stop dictation"]').trigger('click')
    expect(bar.emitted('record')).toEqual([['start'], ['stop']])
  })

  it('opens the message and dictates while a finger holds the agent button', async () => {
    const manual = createManualTimer()
    const getDevice = (isRecording: boolean) => ({
      timer: manual.timer,
      dictation: { isRecording, isFinishing: false },
    })
    const bar = mountBar({ device: getDevice(false) })
    await bar.get('.message-field__agent').trigger('pointerdown', { button: 0, pointerId: 1 })
    manual.fire()
    expect(bar.emitted('update:composing')).toEqual([[true]])
    expect(bar.emitted('record')).toEqual([['start']])

    await bar.setProps({ composing: true, device: getDevice(true) })
    window.dispatchEvent(new PointerEvent('pointerup', { pointerId: 1 }))
    expect(bar.emitted('record')).toEqual([['start'], ['stop']])
    expect(bar.emitted('send')).toBeUndefined()
  })
})
