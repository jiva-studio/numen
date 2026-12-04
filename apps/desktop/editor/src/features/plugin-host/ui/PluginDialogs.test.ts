/** A plugin dialog that throws is reported for closing and handed to the error handler of the window, and the dialogs beside it stay drawn. */
import { describe, expect, it, vi } from 'vitest'
import { createApp, defineComponent, h } from 'vue'
import type { OpenDialog } from '../model/createDialogStack'
import PluginDialogs from './PluginDialogs.vue'

const fine = defineComponent({ render: () => h('p', 'fine') })
const broken = defineComponent({
  setup: () => {
    throw new Error('the plugin dialog is broken')
  },
})

function mountDialogs(entries: OpenDialog[]) {
  const host = document.createElement('div')
  const onFail = vi.fn()
  const errorHandler = vi.fn()
  const app = createApp(PluginDialogs, { entries, onFail })
  app.config.errorHandler = errorHandler
  app.mount(host)
  return { host, onFail, errorHandler }
}

describe('PluginDialogs', () => {
  it('draws each open dialog', () => {
    const { host } = mountDialogs([{ id: 1, options: { component: fine } }])
    expect(host.textContent).toBe('fine')
  })

  it('reports the dialog that throws while it draws and keeps the others', () => {
    const { host, onFail } = mountDialogs([
      { id: 1, options: { component: fine } },
      { id: 2, options: { component: broken } },
    ])
    expect(onFail.mock.calls).toStrictEqual([[2]])
    expect(host.textContent).toBe('fine')
  })

  it('calls the error handler of the window with the error of the dialog that throws', () => {
    const { errorHandler } = mountDialogs([{ id: 2, options: { component: broken } }])
    expect(errorHandler.mock.calls).toEqual([
      [new Error('the plugin dialog is broken'), expect.anything(), expect.any(String)],
    ])
  })
})
