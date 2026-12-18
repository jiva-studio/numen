import { afterEach, describe, expect, it } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import ModelSheet from './ModelSheet.vue'

const FLASH = { connectionId: 'numen-agent', value: 'example/flash', title: 'Flash' }
const HERON = { connectionId: 'numen-agent', value: 'example/heron', title: 'Heron' }

afterEach(() => {
  document.body.innerHTML = ''
})

describe('the sheet of models', () => {
  it('emits the model chosen', async () => {
    const sheet = mount(ModelSheet, {
      attachTo: document.body,
      props: { models: [FLASH, HERON], inUse: FLASH, open: true, isLoading: false, problem: '' },
    })
    await flushPromises()
    const heron = [...document.querySelectorAll('button')].find((one) =>
      one.textContent?.includes('Heron'),
    )
    heron?.click()
    await flushPromises()
    expect(sheet.emitted('choose')).toEqual([[HERON]])
  })

  it('keeps an empty sheet readable while the model list loads or fails', async () => {
    const sheet = mount(ModelSheet, {
      attachTo: document.body,
      props: { models: [], inUse: null, open: true, isLoading: true, problem: '' },
    })
    const getStatus = () => document.querySelector('[role="dialog"] [role="status"]')?.textContent
    await flushPromises()

    expect(getStatus()).toBe('Loading models…')
    await sheet.setProps({ isLoading: false })
    expect(getStatus()).toBe('No models available')
    await sheet.setProps({ problem: 'Numen Compute did not start' })
    expect(getStatus()).toBe('Numen Compute did not start')
  })
})
