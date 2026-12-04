/** A plugin dialog that throws is reported for closing and handed to the error handler of the window, and the dialogs beside it stay drawn. */
import { mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import { defineComponent, h } from 'vue'
import type { OpenDialog } from '../model/createDialogStack'
import PluginDialogs from './PluginDialogs.vue'

const fine = defineComponent({ render: () => h('p', 'fine') })
const broken = defineComponent({
  setup: () => {
    throw new Error('the plugin dialog is broken')
  },
})

describe('PluginDialogs', () => {
  it('draws each open dialog', () => {
    const entries: OpenDialog[] = [{ id: 1, options: { component: fine } }]
    const wrapper = mount(PluginDialogs, { props: { entries } })
    expect(wrapper.text()).toBe('fine')
  })

  it('reports the dialog that throws while it draws and keeps the others', () => {
    const entries: OpenDialog[] = [
      { id: 1, options: { component: fine } },
      { id: 2, options: { component: broken } },
    ]
    const wrapper = mount(PluginDialogs, { props: { entries } })
    expect(wrapper.emitted('fail')).toStrictEqual([[2]])
    expect(wrapper.text()).toBe('fine')
  })

  it('hands the error of the dialog that throws to the error handler of the window', () => {
    const entries: OpenDialog[] = [{ id: 2, options: { component: broken } }]
    const errorHandler = vi.fn()
    mount(PluginDialogs, { props: { entries }, global: { config: { errorHandler } } })
    expect(errorHandler.mock.calls).toEqual([
      [new Error('the plugin dialog is broken'), expect.anything(), expect.any(String)],
    ])
  })
})
