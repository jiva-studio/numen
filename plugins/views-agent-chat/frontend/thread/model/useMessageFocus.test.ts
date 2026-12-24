import { flushPromises, mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import { defineComponent, h, shallowRef } from 'vue'
import type { MessageFocus, Turn } from '../../types'
import { useMessageFocus } from './useMessageFocus'

const createTurn = (id: string): Turn => ({ id, text: id, voice: 'response' })

describe('a message opened from a link', () => {
  it('keeps the target visible during paging and moves focus on the next link', async () => {
    vi.stubGlobal(
      'ResizeObserver',
      class {
        observe = (): void => undefined
        disconnect = (): void => undefined
      },
    )
    const focus = shallowRef<MessageFocus>()
    const turns = shallowRef([createTurn('first'), createTurn('second')])
    let start = 600
    const thread = mount(
      defineComponent(() => {
        const area = shallowRef<HTMLElement | null>(null)
        useMessageFocus({
          area,
          getFocus: () => focus.value,
          getTurns: () => turns.value,
          getRow: (id) => area.value?.querySelector<HTMLElement>(`[data-id="${id}"]`) ?? undefined,
        })
        return () =>
          h(
            'div',
            { ref: area },
            turns.value.map(({ id }) => h('article', { key: id, 'data-id': id, tabindex: -1 })),
          )
      }),
      { attachTo: document.body },
    )
    try {
      const area: HTMLElement = thread.element
      const first = thread.get('[data-id="first"]').element as HTMLElement
      const second = thread.get('[data-id="second"]').element as HTMLElement
      vi.spyOn(area, 'getBoundingClientRect').mockReturnValue(new DOMRect(0, 0, 300, 400))
      vi.spyOn(first, 'getBoundingClientRect').mockImplementation(
        () => new DOMRect(0, start - area.scrollTop, 300, 100),
      )
      vi.spyOn(second, 'getBoundingClientRect').mockImplementation(
        () => new DOMRect(0, start + 100 - area.scrollTop, 300, 100),
      )
      focus.value = { messageId: 'first' }
      await flushPromises()
      expect(document.activeElement).toBe(first)
      expect(area.scrollTop).toBe(450)

      start += 200
      turns.value = [createTurn('earlier'), ...turns.value]
      await flushPromises()
      expect(area.scrollTop).toBe(650)

      focus.value = { messageId: 'second' }
      await flushPromises()
      expect(document.activeElement).toBe(second)
      expect(area.scrollTop).toBe(750)
      turns.value = [...turns.value, { ...createTurn('reply'), state: 'arriving' }]
      await flushPromises()
      expect(area.scrollTop).toBe(750)
      expect(document.activeElement).toBe(second)

      focus.value = undefined
      await flushPromises()
      const getTop = () => Array.from(area.children).indexOf(first) * 100 - area.scrollTop
      vi.spyOn(first, 'getBoundingClientRect').mockImplementation(
        () => new DOMRect(0, getTop(), 300, 100),
      )
      area.scrollTop = 125
      const offset = getTop()
      turns.value = [createTurn('oldest'), ...turns.value.slice(0, -1)]
      await flushPromises()
      expect(getTop()).toBe(offset)
    } finally {
      thread.unmount()
      vi.unstubAllGlobals()
    }
  })
})
