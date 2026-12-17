/**
 * How the phone starts its core once the app is shown: what the core answered, and the reason it did not start.
 */
import { describe, expect, it } from 'vitest'
import { defineComponent, h } from 'vue'
import { flushPromises, mount } from '@vue/test-utils'
import { useAppStart } from './useAppStart'

function mountStart<T>(start: () => Promise<T>) {
  let app!: ReturnType<typeof useAppStart<T>>
  const wrapper = mount(
    defineComponent({
      setup() {
        app = useAppStart(start)
        return () => h('div')
      },
    }),
  )
  return { app, wrapper }
}

describe('useAppStart', () => {
  it('holds nothing until the core answers, then holds what it answered', async () => {
    let answer: (port: number) => void = () => undefined
    const { app, wrapper } = mountStart(
      () =>
        new Promise<number>((resolve) => {
          answer = resolve
        }),
    )

    expect(app.value.value).toBeNull()
    answer(41234)
    await flushPromises()

    expect(app.value.value).toBe(41234)
    expect(app.errorMessage.value).toBe('')
    wrapper.unmount()
  })

  it('holds nothing and says why when the core does not start', async () => {
    const { app, wrapper } = mountStart(async () => {
      throw new Error('the core stopped')
    })
    await flushPromises()

    expect(app.value.value).toBeNull()
    expect(app.errorMessage.value).not.toBe('')
    wrapper.unmount()
  })
})
