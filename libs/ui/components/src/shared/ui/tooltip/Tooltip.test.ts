import { defineComponent, ref } from 'vue'
import { flushPromises, mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import Tooltip from './Tooltip.vue'
import { POINTER_CLEARANCE } from './placement'
import { useTooltip } from './useTooltip'

const wholeWindow = {
  watch: () => () => undefined,
  watchWhole: () => () => undefined,
  watchFreeSpace: (took: (size: { width: number; height: number }) => void) => {
    took({ width: 1000, height: 800 })
    return () => undefined
  },
}

const mountTooltip = (slot: string) => {
  return mount(Tooltip, {
    props: { at: { x: 100, y: 200, width: 20, height: 20 } },
    slots: { default: slot },
  })
}

describe('the tooltip of the library', () => {
  it('is announced as one, and says what it was given to say', () => {
    const tooltip = mountTooltip('What this is')

    expect(tooltip.findAll('[role="tooltip"]')).toHaveLength(1)
    expect(tooltip.text()).toBe('What this is')
  })

  it('follows the pointer until it shows, and then stays where it showed', async () => {
    const tooltip = mount(Tooltip, {
      props: { at: { x: 100, y: 200 }, viewport: wholeWindow },
      slots: { default: 'Whole value' },
      attachTo: document.body,
    })
    const getPlace = () => {
      const style = tooltip.get('[role="tooltip"]').attributes('style') ?? ''
      return [/inset-inline-start: (\d+)px/, /inset-block-start: (\d+)px/].map((pattern) =>
        Number(pattern.exec(style)?.[1]),
      )
    }
    await flushPromises()
    expect(getPlace()).toEqual([100, 200 + POINTER_CLEARANCE])

    window.dispatchEvent(new MouseEvent('pointermove', { clientX: 140, clientY: 210 }))
    await flushPromises()
    expect(getPlace()).toEqual([140, 210 + POINTER_CLEARANCE])

    await tooltip.get('[role="tooltip"]').trigger('animationstart')
    window.dispatchEvent(new MouseEvent('pointermove', { clientX: 300, clientY: 300 }))
    await flushPromises()
    expect(getPlace()).toEqual([140, 210 + POINTER_CLEARANCE])
    tooltip.unmount()
  })

  it('is raised at the pointer by a hover and at the element by focus', async () => {
    const Harness = defineComponent({
      setup: () => ({ tip: useTooltip() }),
      template: `<button class="one" @mouseenter="tip.open($event, 'Label')" @focus="tip.open($event, 'Label')" />`,
    })
    const wrapper = mount(Harness, { attachTo: document.body })
    const tip = (wrapper.vm as unknown as { tip: ReturnType<typeof useTooltip> }).tip

    await wrapper.find('.one').trigger('mouseenter', { clientX: 30, clientY: 40 })
    expect(tip.at.value).toEqual({ x: 30, y: 40 })

    tip.close()
    await wrapper.find('.one').trigger('focus')
    expect(tip.at.value).toEqual({ x: 0, y: 0, width: 0, height: 0 })
    wrapper.unmount()
  })

  it('says the tags it was given, in the order it was given them', () => {
    const tooltip = mountTooltip('Port, Sea, Quay')

    expect(tooltip.text()).toBe('Port, Sea, Quay')
  })

  it('opens for the target element, updates reactive text, and closes on empty text', async () => {
    const dynamic = ref('First')
    const Harness = defineComponent({
      components: { Tooltip },
      setup() {
        const tip = useTooltip()
        return { tip, dynamic }
      },
      template: `
        <div>
          <button class="one" :aria-describedby="tip.describedBy.value" @mouseenter="tip.open($event, () => dynamic)" @mouseleave="tip.close" />
          <button class="empty" @mouseenter="tip.open($event, '')" />
          <Tooltip v-if="tip.at.value" :id="tip.id" :at="tip.at.value">{{ tip.text.value }}</Tooltip>
        </div>
      `,
    })
    const wrapper = mount(Harness)
    expect(wrapper.find('[role="tooltip"]').exists()).toBe(false)
    expect(wrapper.find('.one').attributes('aria-describedby')).toBeUndefined()

    await wrapper.find('.one').trigger('mouseenter')
    expect(wrapper.find('[role="tooltip"]').text()).toBe('First')
    expect(wrapper.find('.one').attributes('aria-describedby')).toBe(
      wrapper.find('[role="tooltip"]').attributes('id'),
    )

    dynamic.value = 'Second'
    await wrapper.vm.$nextTick()
    expect(wrapper.find('[role="tooltip"]').text()).toBe('Second')

    await wrapper.find('.empty').trigger('mouseenter')
    expect(wrapper.find('[role="tooltip"]').exists()).toBe(false)
  })

  describe('closing', () => {
    const mountWithOpenTooltip = async () => {
      const Harness = defineComponent({
        components: { Tooltip },
        setup: () => ({ tip: useTooltip() }),
        template: `
          <div>
            <button class="one" @mouseenter="tip.open($event, 'Label')" />
            <Tooltip v-if="tip.at.value" :at="tip.at.value">{{ tip.text.value }}</Tooltip>
          </div>
        `,
      })
      const wrapper = mount(Harness, { attachTo: document.body })
      await wrapper.find('.one').trigger('mouseenter')
      expect(wrapper.find('[role="tooltip"]').exists()).toBe(true)
      return wrapper
    }

    it('closes when the element it describes is removed from the document', async () => {
      const wrapper = await mountWithOpenTooltip()

      wrapper.find('.one').element.remove()
      await flushPromises()

      expect(wrapper.find('[role="tooltip"]').exists()).toBe(false)
      wrapper.unmount()
    })

    it.each(['pointerdown', 'keydown', 'wheel'])('closes on %s', async (name) => {
      const wrapper = await mountWithOpenTooltip()

      window.dispatchEvent(new Event(name))
      await flushPromises()

      expect(wrapper.find('[role="tooltip"]').exists()).toBe(false)
      wrapper.unmount()
    })

    it('closes when the window loses focus', async () => {
      const wrapper = await mountWithOpenTooltip()

      window.dispatchEvent(new Event('blur'))
      await flushPromises()

      expect(wrapper.find('[role="tooltip"]').exists()).toBe(false)
      wrapper.unmount()
    })

    it('closes when the document or an ancestor of the element scrolls', async () => {
      const wrapper = await mountWithOpenTooltip()
      document.dispatchEvent(new Event('scroll'))
      await flushPromises()
      expect(wrapper.find('[role="tooltip"]').exists()).toBe(false)

      await wrapper.find('.one').trigger('mouseenter')
      wrapper.element.dispatchEvent(new Event('scroll'))
      await flushPromises()
      expect(wrapper.find('[role="tooltip"]').exists()).toBe(false)
      wrapper.unmount()
    })

    it('stays open through the blur and the scroll of an unrelated element', async () => {
      const wrapper = await mountWithOpenTooltip()
      const other = document.createElement('input')
      const list = document.createElement('div')
      document.body.append(other, list)

      other.dispatchEvent(new FocusEvent('blur'))
      list.dispatchEvent(new Event('scroll'))
      await flushPromises()

      expect(wrapper.find('[role="tooltip"]').exists()).toBe(true)
      other.remove()
      list.remove()
      wrapper.unmount()
    })
  })
})
