import { afterEach, describe, expect, it } from 'vitest'
import { mount, type VueWrapper } from '@vue/test-utils'
import { defineComponent, h, nextTick, ref } from 'vue'
import { useToolbarFocus } from './useToolbarFocus'

const mounted: VueWrapper[] = []

function mountToolbar(initialIds: readonly string[], hasToolbar = true) {
  const ids = ref<readonly string[]>(initialIds)
  const visible = ref(hasToolbar)
  const Host = defineComponent({
    setup() {
      const toolbar = ref<HTMLElement | null>(null)
      const { onKeydown, onFocusin } = useToolbarFocus(toolbar)
      return { toolbar, ids, visible, onKeydown, onFocusin }
    },
    render() {
      if (!this.visible) return h('div')
      return h(
        'div',
        {
          ref: 'toolbar',
          role: 'toolbar',
          onKeydown: this.onKeydown,
          onFocusin: this.onFocusin,
        },
        [
          ...this.ids.map((id) =>
            h('button', { key: id, 'data-title-bar-focusable': '', 'data-id': id }, id),
          ),
          h('span', { 'data-non-focusable': '' }, 'label'),
        ],
      )
    },
  })

  const wrapper = mount(Host, { attachTo: document.body })
  mounted.push(wrapper)
  return { wrapper, ids, visible }
}

afterEach(() => {
  while (mounted.length > 0) mounted.pop()?.unmount()
  document.body.replaceChildren()
})

describe('useToolbarFocus', () => {
  it('initializes tab order, moves focus with arrow/Home/End keys, and prevents default', () => {
    const { wrapper } = mountToolbar(['a', 'b', 'c'])
    const buttons = wrapper.findAll('button').map((w) => w.element as HTMLButtonElement)

    expect(buttons.map((b) => b.tabIndex)).toStrictEqual([0, -1, -1])

    const right = new KeyboardEvent('keydown', {
      key: 'ArrowRight',
      bubbles: true,
      cancelable: true,
    })
    buttons[0]!.dispatchEvent(right)
    expect(right.defaultPrevented).toBe(true)
    expect(document.activeElement).toBe(buttons[1])
    expect(buttons.map((b) => b.tabIndex)).toStrictEqual([-1, 0, -1])

    const end = new KeyboardEvent('keydown', { key: 'End', bubbles: true, cancelable: true })
    buttons[1]!.dispatchEvent(end)
    expect(end.defaultPrevented).toBe(true)
    expect(document.activeElement).toBe(buttons[2])
    expect(buttons.map((b) => b.tabIndex)).toStrictEqual([-1, -1, 0])

    const home = new KeyboardEvent('keydown', { key: 'Home', bubbles: true, cancelable: true })
    buttons[2]!.dispatchEvent(home)
    expect(home.defaultPrevented).toBe(true)
    expect(document.activeElement).toBe(buttons[0])
    expect(buttons.map((b) => b.tabIndex)).toStrictEqual([0, -1, -1])

    const left = new KeyboardEvent('keydown', { key: 'ArrowLeft', bubbles: true, cancelable: true })
    buttons[0]!.dispatchEvent(left)
    expect(left.defaultPrevented).toBe(true)
    expect(document.activeElement).toBe(buttons[2])
    expect(buttons.map((b) => b.tabIndex)).toStrictEqual([-1, -1, 0])
  })

  it('ignores non-navigation keys and events from non-focusable children', () => {
    const { wrapper } = mountToolbar(['a', 'b'])
    const buttons = wrapper.findAll('button').map((w) => w.element as HTMLButtonElement)
    const label = wrapper.get('[data-non-focusable]').element as HTMLElement

    const enter = new KeyboardEvent('keydown', { key: 'Enter', bubbles: true, cancelable: true })
    buttons[0]!.dispatchEvent(enter)
    expect(enter.defaultPrevented).toBe(false)

    const fromLabel = new KeyboardEvent('keydown', {
      key: 'ArrowRight',
      bubbles: true,
      cancelable: true,
    })
    label.dispatchEvent(fromLabel)
    expect(fromLabel.defaultPrevented).toBe(false)
    expect(buttons.map((b) => b.tabIndex)).toStrictEqual([0, -1])
  })

  it('updates tab order on focusin of a button and ignores focusin of non-focusable elements', () => {
    const { wrapper } = mountToolbar(['a', 'b', 'c'])
    const buttons = wrapper.findAll('button').map((w) => w.element as HTMLButtonElement)
    const label = wrapper.get('[data-non-focusable]').element as HTMLElement

    buttons[2]!.dispatchEvent(new FocusEvent('focusin', { bubbles: true }))
    expect(buttons.map((b) => b.tabIndex)).toStrictEqual([-1, -1, 0])

    label.dispatchEvent(new FocusEvent('focusin', { bubbles: true }))
    expect(buttons.map((b) => b.tabIndex)).toStrictEqual([-1, -1, 0])
  })

  it('resets tab order to the first remaining button when the current button is removed', async () => {
    const { wrapper, ids } = mountToolbar(['a', 'b', 'c'])
    const buttons = wrapper.findAll('button').map((w) => w.element as HTMLButtonElement)

    buttons[2]!.dispatchEvent(new FocusEvent('focusin', { bubbles: true }))
    expect(buttons.map((b) => b.tabIndex)).toStrictEqual([-1, -1, 0])

    ids.value = ['a', 'b']
    await nextTick()

    const remaining = wrapper.findAll('button').map((w) => w.element as HTMLButtonElement)
    expect(remaining.map((b) => b.tabIndex)).toStrictEqual([0, -1])
  })

  it('handles a missing toolbar ref safely', () => {
    const { wrapper } = mountToolbar(['a'], false)
    expect(() =>
      wrapper.vm.onKeydown(new KeyboardEvent('keydown', { key: 'ArrowRight' })),
    ).not.toThrow()
    expect(() => wrapper.vm.onFocusin(new FocusEvent('focusin'))).not.toThrow()
  })
})
