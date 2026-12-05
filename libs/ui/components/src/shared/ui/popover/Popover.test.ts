/**
 * What opens the panel of a bar chip, what closes it, and what the chip says while it is closed.
 */
import { mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { nextTick } from 'vue'
import Popover from './Popover.vue'

let mounted: VueWrapper | null = null

afterEach(() => {
  mounted?.unmount()
  mounted = null
  document.body.innerHTML = ''
})

const draw = (props: Record<string, unknown> = {}) => {
  mounted = mount(Popover, {
    props: { title: 'Running plugins', label: '3 plugins run', ...props },
    slots: {
      trigger: '<span class="figure">3</span>',
      default: `<template #default="{ close }"><button class="inside" @click="close">Close</button></template>`,
    },
    attachTo: document.body,
  })
  return mounted
}

const open = async (view: VueWrapper): Promise<void> => {
  await view.get('button').trigger('click')
  await nextTick()
}

const getPanel = (view: VueWrapper) => view.find('[role="dialog"]')

const press = (target: Element): void => {
  target.dispatchEvent(
    new PointerEvent('pointerdown', { bubbles: true, composed: true, button: 0 }),
  )
}

describe('the panel of a bar chip', () => {
  it('is closed until the chip is pressed, and the chip says so', async () => {
    const view = draw()
    expect(getPanel(view).exists()).toBe(false)
    expect(view.get('button').attributes('aria-expanded')).toBe('false')

    await open(view)

    expect(getPanel(view).attributes('aria-label')).toBe('Running plugins')
    expect(view.get('button').attributes('aria-expanded')).toBe('true')
  })

  it('closes when the chip is pressed again', async () => {
    const view = draw()
    await open(view)
    await open(view)
    expect(getPanel(view).exists()).toBe(false)
  })

  it('closes on Escape', async () => {
    const view = draw()
    await open(view)
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }))
    await nextTick()
    expect(getPanel(view).exists()).toBe(false)
  })

  it('closes on a press outside, and stays open on a press inside', async () => {
    const view = draw()
    await open(view)

    press(view.get('.inside').element)
    await nextTick()
    expect(getPanel(view).exists()).toBe(true)

    press(document.body)
    await nextTick()
    expect(getPanel(view).exists()).toBe(false)
  })

  it('closes when its content calls close', async () => {
    const view = draw()
    await open(view)
    await view.get('.inside').trigger('click')
    expect(getPanel(view).exists()).toBe(false)
  })

  it('says it opened and closed', async () => {
    const view = draw()
    await open(view)
    await open(view)
    expect(view.emitted('open')).toHaveLength(1)
    expect(view.emitted('close')).toHaveLength(1)
  })

  it('says it closed after it is unmounted while open', async () => {
    const onClose = vi.fn()
    const view = draw({ onClose })
    await open(view)
    view.unmount()
    expect(onClose).toHaveBeenCalledTimes(1)
    mounted = null
  })

  it('opens nothing while there is nothing to show, and closes what is open', async () => {
    const view = draw({ hasPanel: false })
    await open(view)
    expect(getPanel(view).exists()).toBe(false)

    await view.setProps({ hasPanel: true })
    await open(view)
    expect(getPanel(view).exists()).toBe(true)

    await view.setProps({ hasPanel: false })
    expect(getPanel(view).exists()).toBe(false)
  })

  it('names the chip and shows the name as a tooltip while the panel is closed', async () => {
    const view = draw()
    expect(view.get('button').attributes('aria-label')).toBe('3 plugins run')

    await view.get('button').trigger('mouseenter')
    expect(document.body.querySelector('[role="tooltip"]')?.textContent?.trim()).toBe(
      '3 plugins run',
    )

    await open(view)
    expect(document.body.querySelector('[role="tooltip"]')).toBeNull()
  })

  it('has no name and no tooltip where it was given no label', async () => {
    const view = draw({ label: '' })
    expect(view.get('button').attributes('aria-label')).toBeUndefined()
    await view.get('button').trigger('mouseenter')
    expect(document.body.querySelector('[role="tooltip"]')).toBeNull()
  })

  it('puts the attributes it is given on the element that holds the chip and the panel', () => {
    const view = draw({ class: 'bar-item', 'data-kind': 'plugins' })
    expect(view.classes()).toContain('bar-item')
    expect(view.attributes('data-kind')).toBe('plugins')
  })
})
