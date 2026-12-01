import { describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { defineComponent, h, nextTick, ref, shallowRef } from 'vue'
import { useTopLayerPopover } from './useTopLayerPopover'

describe('useTopLayerPopover', () => {
  it('places the popover below the trigger, tracks window resize while open, and removes the listener on close and unmount', async () => {
    Object.assign(window, { innerWidth: 1000, innerHeight: 800 })
    const triggerEl = document.createElement('button')
    const popoverEl = document.createElement('div')
    let rect = new DOMRect(600, 20, 100, 30)
    vi.spyOn(triggerEl, 'getBoundingClientRect').mockImplementation(() => rect)

    const isOpen = ref(false)
    const trigger = shallowRef<HTMLElement | null>(triggerEl)
    const popover = shallowRef<HTMLElement | null>(popoverEl)

    let popoverStyle: ReturnType<typeof useTopLayerPopover>['style'] | undefined
    const Host = defineComponent({
      setup() {
        const { style } = useTopLayerPopover(isOpen, trigger, popover)
        popoverStyle = style
        return () => h('div')
      },
    })

    const wrapper = mount(Host)

    isOpen.value = true
    await nextTick()
    expect(popoverStyle?.value).toStrictEqual({
      top: 'calc(50px + var(--popover-offset))',
      right: '300px',
    })

    rect = new DOMRect(500, 20, 100, 30)
    window.dispatchEvent(new Event('resize'))
    expect(popoverStyle?.value).toStrictEqual({
      top: 'calc(50px + var(--popover-offset))',
      right: '400px',
    })

    isOpen.value = false
    await nextTick()
    rect = new DOMRect(400, 20, 100, 30)
    window.dispatchEvent(new Event('resize'))
    expect(popoverStyle?.value.right).toBe('400px')

    isOpen.value = true
    await nextTick()
    expect(popoverStyle?.value.right).toBe('500px')

    wrapper.unmount()
    rect = new DOMRect(300, 20, 100, 30)
    window.dispatchEvent(new Event('resize'))
    expect(popoverStyle?.value.right).toBe('500px')
  })

  it('leaves style untouched when the trigger ref is null', async () => {
    const isOpen = ref(false)
    const trigger = shallowRef<HTMLElement | null>(null)
    const popover = shallowRef<HTMLElement | null>(null)

    let popoverStyle: ReturnType<typeof useTopLayerPopover>['style'] | undefined
    const Host = defineComponent({
      setup() {
        const { style } = useTopLayerPopover(isOpen, trigger, popover)
        popoverStyle = style
        return () => h('div')
      },
    })

    const wrapper = mount(Host)
    isOpen.value = true
    await nextTick()

    expect(popoverStyle?.value).toStrictEqual({})
    wrapper.unmount()
  })
})
