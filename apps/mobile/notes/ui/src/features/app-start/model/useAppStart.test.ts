/**
 * How the phone starts its core once the app is shown: starting until the core answers, and the reason it did not
 * start.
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
  it('is starting until the core answers, then holds what it answered', async () => {
    let answer: (port: number) => void = () => undefined
    const { app, wrapper } = mountStart(
      () =>
        new Promise<number>((resolve) => {
          answer = resolve
        }),
    )

    expect(app.isStarting.value).toBe(true)
    answer(41234)
    await flushPromises()

    expect(app.isStarting.value).toBe(false)
    expect(app.value.value).toBe(41234)
    expect(app.errorMessage.value).toBe('')
    wrapper.unmount()
  })

  it('stops starting and says why when the core does not start', async () => {
    const { app, wrapper } = mountStart(async () => {
      throw new Error('the core stopped')
    })
    await flushPromises()

    expect(app.isStarting.value).toBe(false)
    expect(app.value.value).toBeNull()
    expect(app.errorMessage.value).not.toBe('')

    app.clearError()
    expect(app.errorMessage.value).toBe('')
    wrapper.unmount()
  })
})
