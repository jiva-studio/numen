/**
 * What the popup adds to the list: that it is drawn at the end of the document, how it is put
 * away, and where the keyboard goes afterwards.
 */
import { mount } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h, nextTick, ref } from 'vue'
import SearchableListPopup from './SearchableListPopup.vue'
import { useListFocus, type ScrollableRows } from './useListFocus'
import { useListMeasure } from './useListMeasure'

type PopupProps = InstanceType<typeof SearchableListPopup>['$props']

let mounted: { unmount: () => void } | null = null

const mountPopup = (props: Partial<PopupProps> = {}) => {
  const popup = mount(SearchableListPopup, {
    props: {
      items: [
        { id: 'small', text: 'Small' },
        { id: 'large', text: 'Large' },
      ],
      words: { label: 'Sizes', placeholder: 'Search sizes' },
      placement: { at: { x: 40, y: 60 } },
      ...props,
    },
    attachTo: document.body,
  })
  mounted = popup
  return popup
}

const getFrame = () => document.body.querySelector<HTMLElement>('[data-numen-searchable-list]')

afterEach(() => {
  mounted?.unmount()
  mounted = null
})

describe('the popup', () => {
  it('is drawn at the end of the document', async () => {
    mountPopup()
    await nextTick()
    expect(getFrame()?.parentElement).toBe(document.body)
  })

  it('asks to close on Escape and on a press outside', async () => {
    const popup = mountPopup()
    await nextTick()
    getFrame()!
      .querySelector('input')!
      .dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
    document.body.dispatchEvent(new PointerEvent('pointerdown', { bubbles: true }))
    expect(popup.emitted('close')?.length).toBeGreaterThanOrEqual(2)
  })

  it('passes what is chosen on, and the item in force back', async () => {
    const popup = mountPopup()
    await nextTick()
    document.body.querySelectorAll<HTMLElement>('[role="option"]')[1]!.click()
    expect(popup.emitted('select')).toStrictEqual([['large']])
    expect(popup.emitted('update:modelValue')).toStrictEqual([['large']])
  })

  it('returns the keyboard to its from element on closing', () => {
    const asker = document.createElement('button')
    document.body.append(asker)
    const popup = mountPopup({ from: asker })
    popup.unmount()
    mounted = null
    expect(document.activeElement).toBe(asker)
    asker.remove()
  })

  it('scrolls to the active row and measures on mount and updates', async () => {
    const scrollToActive = vi.fn<() => void>()
    const rowList = ref<ScrollableRows | null>({ scrollToActive })
    const activeIndex = ref(0)
    const model = ref<string | null>('small')
    const onMount = vi.fn<() => void>()
    const measure = vi.fn<() => void>()
    const watchedSource = ref(0)

    const Host = defineComponent({
      setup() {
        useListFocus({ input: ref(null), rowList, activeIndex, model })
        useListMeasure({ mount: onMount, watched: [watchedSource], measure })
        return () => h('div')
      },
    })
    const wrapper = mount(Host)
    expect(onMount).toHaveBeenCalledTimes(1)
    expect(measure).toHaveBeenCalledTimes(0)

    await nextTick()
    await nextTick()
    expect(scrollToActive).toHaveBeenCalledTimes(1)
    expect(measure).toHaveBeenCalledTimes(1)

    activeIndex.value = 1
    watchedSource.value = 1
    await nextTick()
    await nextTick()
    expect(scrollToActive).toHaveBeenCalledTimes(2)
    expect(measure).toHaveBeenCalledTimes(2)

    rowList.value = null
    model.value = 'large'
    await nextTick()
    await nextTick()
    expect(scrollToActive).toHaveBeenCalledTimes(2)
    wrapper.unmount()
  })
})
