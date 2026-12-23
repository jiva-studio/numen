import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h, ref, shallowRef } from 'vue'
import { useEndScroll } from './useEndScroll'

const TURNS = 1000

afterEach(() => {
  vi.unstubAllGlobals()
})

async function mountChat(scrollTop: number) {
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
  let height = 400
  const chat = mount(
    defineComponent(() => {
      const scroller = shallowRef<HTMLElement | null>(null)
      useEndScroll(scroller, () => space.value)
      return () => h('div', { ref: scroller, 'data-space': space.value })
    }),
  )
  const element: HTMLElement = chat.element
  Object.defineProperties(element, {
    scrollHeight: { get: () => TURNS + Number(element.dataset['space']) },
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
  element.scrollTop = scrollTop
  return { element, space, setHeight }
}

describe('a chat at its end', () => {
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
