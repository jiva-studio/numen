import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h, ref, shallowRef } from 'vue'
import { useEndScroll } from './useEndScroll'
import type { ChatTarget } from '../lib/replyLinks'

const TURNS = 1000

afterEach(() => {
  vi.unstubAllGlobals()
})

async function mountChat(scrollTop?: number) {
  let tell: ResizeObserverCallback = () => undefined
  vi.stubGlobal(
    'ResizeObserver',
    class {
      constructor(callback: ResizeObserverCallback) {
        tell = callback
      }
      observe = (): void => undefined
      disconnect = (): void => undefined
    },
  )
  const space = ref(100)
  const replyHeight = ref(0)
  let height = 400
  const chat = mount(
    defineComponent(() => {
      const scroller = shallowRef<HTMLElement | null>(null)
      useEndScroll(scroller, () => space.value, {
        getTarget: () => undefined,
        getRow: () => undefined,
        getTurns: () => [],
        getHeaderHeight: () => 0,
        getLive: () => replyHeight.value,
      })
      return () =>
        h('div', { ref: scroller, 'data-space': space.value, 'data-reply': replyHeight.value })
    }),
  )
  const element: HTMLElement = chat.element
  Object.defineProperties(element, {
    scrollHeight: {
      get: () => TURNS + Number(element.dataset['space']) + Number(element.dataset['reply']),
    },
    clientHeight: { get: () => height },
  })
  const setHeight = async (next: number): Promise<void> => {
    height = next
    const size = { inlineSize: 300, blockSize: next }
    tell([{ borderBoxSize: [size] } as unknown as ResizeObserverEntry], {
      observe: () => undefined,
      unobserve: () => undefined,
      disconnect: () => undefined,
    })
    await flushPromises()
  }
  await setHeight(height)
  if (scrollTop !== undefined) element.scrollTop = scrollTop
  return { element, space, replyHeight, setHeight }
}

describe('a chat at its end', () => {
  it('opens there', async () => {
    const { element } = await mountChat()
    expect(element.scrollTop).toBe(element.scrollHeight)
  })

  it('stays there while a reply grows', async () => {
    const { element, replyHeight } = await mountChat(700)
    replyHeight.value = 60
    await flushPromises()
    expect(element.scrollTop).toBe(element.scrollHeight)
  })

  it('stays where the person scrolled while a reply grows', async () => {
    const { element, replyHeight } = await mountChat(300)
    replyHeight.value = 60
    await flushPromises()
    expect(element.scrollTop).toBe(300)
  })

  it('stays there when the message field grows', async () => {
    const { element, space } = await mountChat(700)
    space.value = 220
    await flushPromises()
    expect(element.scrollTop).toBeGreaterThanOrEqual(820)
  })

  it('stays there when the keyboard makes the page smaller', async () => {
    const { element, setHeight } = await mountChat(700)
    await setHeight(150)
    expect(element.scrollTop).toBeGreaterThanOrEqual(950)
  })
})

describe('a chat read above its end', () => {
  it('keeps its scroll position when the message field grows and the page gets smaller', async () => {
    const { element, space, setHeight } = await mountChat(300)
    space.value = 220
    await setHeight(150)
    expect(element.scrollTop).toBe(300)
  })
})

describe('a chat opened at a message', () => {
  it('keeps the selected row in view while the visible area or earlier messages change', async () => {
    vi.stubGlobal(
      'ResizeObserver',
      class {
        observe = (): void => undefined
        disconnect = (): void => undefined
      },
    )
    const target = shallowRef<ChatTarget>()
    const turns = shallowRef(['first', 'second'])
    const foot = ref(80)
    let start = 550
    const chat = mount(
      defineComponent(() => {
        const scroller = shallowRef<HTMLElement | null>(null)
        useEndScroll(scroller, () => foot.value, {
          getTarget: () => target.value,
          getTurns: () => turns.value.map((messageId) => ({ messageId })),
          getHeaderHeight: () => 60,
          getRow: (id) =>
            scroller.value?.querySelector<HTMLElement>(`[data-id="${id}"]`) ?? undefined,
        })
        return () =>
          h(
            'div',
            { ref: scroller },
            turns.value.map((id) => h('article', { key: id, 'data-id': id, tabindex: -1 })),
          )
      }),
      { attachTo: document.body },
    )
    try {
      const scroller: HTMLElement = chat.element
      const first = chat.get('[data-id="first"]').element as HTMLElement
      const second = chat.get('[data-id="second"]').element as HTMLElement
      vi.spyOn(scroller, 'getBoundingClientRect').mockReturnValue(new DOMRect(0, 0, 300, 400))
      vi.spyOn(first, 'getBoundingClientRect').mockImplementation(
        () => new DOMRect(0, start - scroller.scrollTop, 300, 100),
      )
      vi.spyOn(second, 'getBoundingClientRect').mockImplementation(
        () => new DOMRect(0, start + 100 - scroller.scrollTop, 300, 100),
      )
      target.value = { kind: 'chat', chatId: 'draft', messageId: 'first' }
      await flushPromises()
      expect(document.activeElement).toBe(first)
      expect(scroller.scrollTop).toBe(410)

      start += 200
      turns.value = ['earlier', ...turns.value]
      foot.value = 180
      await flushPromises()
      expect(scroller.scrollTop).toBe(660)
      expect(document.activeElement).toBe(first)

      target.value = { kind: 'chat', chatId: 'draft', messageId: 'second' }
      await flushPromises()
      expect(scroller.scrollTop).toBe(760)
      expect(document.activeElement).toBe(second)

      target.value = undefined
      await flushPromises()
      const getTop = () => Array.from(scroller.children).indexOf(first) * 100 - scroller.scrollTop
      vi.spyOn(first, 'getBoundingClientRect').mockImplementation(
        () => new DOMRect(0, getTop(), 300, 100),
      )
      scroller.scrollTop = 125
      const offset = getTop()
      turns.value = ['oldest', ...turns.value.slice(0, -1)]
      await flushPromises()
      expect(getTop()).toBe(offset)
    } finally {
      chat.unmount()
    }
  })
})
