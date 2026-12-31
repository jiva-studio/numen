import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h, nextTick, ref, shallowRef, watch } from 'vue'
import { useEndScroll } from './useEndScroll'
import type { ChatTarget } from '../lib/replyLinks'

const TURNS = 1000
const cleanups: (() => void)[] = []

afterEach(() => {
  for (const cleanup of cleanups.splice(0)) cleanup()
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
})

async function mountChat(scrollTop?: number, hasFocus = true) {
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
      const focus = {
        getTarget: () => undefined,
        getRow: () => undefined,
        getTurns: () => [],
        getHeaderHeight: () => 0,
        getLive: () => replyHeight.value,
      }
      useEndScroll(scroller, () => space.value, hasFocus ? focus : undefined)
      return () =>
        h('div', { ref: scroller, 'data-space': space.value, 'data-reply': replyHeight.value })
    }),
  )
  cleanups.push(() => chat.unmount())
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
  it('reads the full height after the scroller and its contents appear together', async () => {
    const scroller = shallowRef<HTMLElement | null>(null)
    const chat = mount(
      defineComponent(() => {
        useEndScroll(scroller, () => 100)
        return () => h('div', scroller.value ? 'messages' : '')
      }),
    )
    cleanups.push(() => chat.unmount())
    const element: HTMLElement = chat.element
    Object.defineProperty(element, 'scrollHeight', { get: () => (element.textContent ? 1100 : 0) })
    scroller.value = element
    await nextTick()
    expect(element.scrollTop).toBe(1100)
  })

  it('opens there', async () => {
    const { element } = await mountChat()
    expect(element.scrollTop).toBe(element.scrollHeight)
  })

  it('opens and follows a growing field without message navigation', async () => {
    const { element, space } = await mountChat(undefined, false)
    expect(element.scrollTop).toBe(1100)
    element.scrollTop = 700
    space.value = 200
    await flushPromises()
    expect(element.scrollTop).toBe(1200)
  })

  it('follows a growing reply exactly two pixels from the end', async () => {
    const { element, replyHeight } = await mountChat(698)
    replyHeight.value = 60
    await flushPromises()
    expect(element.scrollTop).toBe(1160)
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
  it('preserves the offset a fraction beyond the two pixel tolerance', async () => {
    const { element, replyHeight } = await mountChat(697.75)
    replyHeight.value = 60
    await flushPromises()
    expect(element.scrollTop).toBe(697.75)
  })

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
      vi.spyOn(scroller, 'getBoundingClientRect').mockReturnValue(new DOMRect(0, 40, 300, 400))
      vi.spyOn(first, 'getBoundingClientRect').mockImplementation(
        () => new DOMRect(0, 40 + start - scroller.scrollTop, 300, 100),
      )
      vi.spyOn(second, 'getBoundingClientRect').mockImplementation(
        () => new DOMRect(0, 40 + start + 100 - scroller.scrollTop, 300, 100),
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
      const getTop = () =>
        40 + Array.from(scroller.children).indexOf(first) * 100 - scroller.scrollTop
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

function mountRows(initialTarget?: ChatTarget) {
  const element = document.createElement('div')
  document.body.append(element)
  Object.defineProperties(element, {
    scrollHeight: { value: 1100 },
    clientHeight: { value: 400 },
  })
  vi.spyOn(element, 'getBoundingClientRect').mockReturnValue(new DOMRect(0, 40, 300, 400))
  const scroller = shallowRef<HTMLElement | null>(element)
  const target = shallowRef(initialTarget)
  const turns = shallowRef<readonly { messageId?: string }[]>([
    { messageId: 'first' },
    { messageId: 'second' },
  ])
  const foot = ref(80)
  const positions = { first: 550, second: 650 }
  function createRow(id: keyof typeof positions) {
    const row = document.createElement('article')
    row.tabIndex = -1
    element.append(row)
    vi.spyOn(row, 'getBoundingClientRect').mockImplementation(
      () => new DOMRect(0, 40 + positions[id] - element.scrollTop, 300, 100),
    )
    return row
  }
  const first = createRow('first')
  const rows = new Map([['first', first], ['second', createRow('second')]])
  const getRow = vi.fn((id: string) => rows.get(id))
  const focus = vi.spyOn(first, 'focus')
  const chat = mount(
    defineComponent(() => {
      useEndScroll(scroller, () => foot.value, {
        getTarget: () => target.value,
        getTurns: () => turns.value,
        getHeaderHeight: () => 60,
        getRow,
      })
      return () => h('div')
    }),
  )
  cleanups.push(() => {
    chat.unmount()
    element.remove()
  })
  return { element, scroller, target, turns, foot, positions, first, getRow, focus }
}

describe('message navigation', () => {
  const first = { kind: 'chat', chatId: 'draft', messageId: 'first' } as const

  it('focuses an existing target once and centers it after the field changes size', async () => {
    const { element, focus, foot, positions } = mountRows(first)
    expect(focus).toHaveBeenCalledWith({ preventScroll: true })
    expect(element.scrollTop).toBe(410)
    watch(foot, () => {
      positions.first += 100
    })
    foot.value = 180
    await flushPromises()
    expect(element.scrollTop).toBe(560)
    expect(focus).toHaveBeenCalledTimes(1)
  })

  it('waits for the missing message and its scroller before focusing it', async () => {
    const { element, focus, scroller, target, turns, foot } = mountRows()
    target.value = { ...first, messageId: 'missing' }
    await nextTick()
    expect(element.scrollTop).toBe(0)
    scroller.value = null
    target.value = first
    turns.value = []
    await nextTick()
    expect(focus).not.toHaveBeenCalled()
    target.value = undefined
    foot.value = 120
    await flushPromises()
    expect(element.scrollTop).toBe(0)
    target.value = first
    scroller.value = element
    await nextTick()
    expect(focus).toHaveBeenCalledTimes(1)
    expect(element.scrollTop).toBe(430)
  })

  it('keeps a target selected during a pending scroll to the end', async () => {
    const { element, target, foot } = mountRows()
    element.scrollTop = 700
    foot.value = 180
    await nextTick()
    target.value = first
    await flushPromises()
    expect(element.scrollTop).toBe(460)
  })

  it('skips the end scroll when a target is active as the field starts growing', async () => {
    const { element, target, foot } = mountRows({ ...first, messageId: 'missing' })
    element.scrollTop = 700
    watch(
      foot,
      () => {
        target.value = undefined
      },
      { flush: 'post' },
    )
    foot.value = 180
    await flushPromises()
    expect(element.scrollTop).toBe(700)
  })
})

describe('preserving the visible message when pages change', () => {
  it('anchors to the next visible row when the previous one ends at the header', async () => {
    const { element, turns, positions, getRow } = mountRows({
      kind: 'chat',
      chatId: 'draft',
      messageId: 'missing',
    })
    element.scrollTop = 590
    turns.value = [
      { messageId: 'earlier' },
      {},
      { messageId: 'first' },
      { messageId: 'second' },
    ]
    await nextTick()
    positions.second += 200
    await flushPromises()
    expect(getRow.mock.calls).toContainEqual(['second'])
    expect(getRow.mock.calls).not.toContainEqual([undefined])
    expect(element.scrollTop).toBe(790)
  })

  it('skips rows removed from the page and preserves the offset when scrolling back', async () => {
    const { element, turns, positions, getRow } = mountRows()
    element.scrollTop = 500
    turns.value = [{ messageId: 'second' }]
    await nextTick()
    positions.second -= 100
    await flushPromises()
    expect(getRow).not.toHaveBeenCalledWith('first')
    expect(element.scrollTop).toBe(400)
  })

  it('keeps the offset when the first message stays or the page becomes empty', async () => {
    const { element, turns, getRow } = mountRows()
    element.scrollTop = 500
    turns.value = [...turns.value, { messageId: 'third' }]
    await nextTick()
    expect(getRow).not.toHaveBeenCalled()
    turns.value = []
    await nextTick()
    turns.value = [{ messageId: 'first' }]
    await flushPromises()
    expect(element.scrollTop).toBe(500)
  })

  it('keeps the offset when every surviving row is above the header', async () => {
    const { element, turns } = mountRows()
    element.scrollTop = 750
    turns.value = [{ messageId: 'earlier' }, ...turns.value]
    await flushPromises()
    expect(element.scrollTop).toBe(750)
  })

  it('skips the adjustment when the scroller is replaced before the next render', async () => {
    const { element, turns, positions, scroller } = mountRows()
    element.scrollTop = 500
    turns.value = [{ messageId: 'earlier' }, ...turns.value]
    await nextTick()
    scroller.value = document.createElement('div')
    positions.first += 200
    await flushPromises()
    expect(element.scrollTop).toBe(500)
  })

  it('skips the adjustment when the visible row is detached before the next render', async () => {
    const { element, turns, positions, first } = mountRows()
    element.scrollTop = 500
    turns.value = [{ messageId: 'earlier' }, ...turns.value]
    await nextTick()
    first.remove()
    positions.first += 200
    await flushPromises()
    expect(element.scrollTop).toBe(500)
  })
})
