/** The root of the page carries the scroll bars the window draws, and follows the setting and the platform. */
import { afterEach, describe, expect, it } from 'vitest'
import { nextTick, ref } from 'vue'
import type { WindowPlatform } from '../lib/corners'
import { followScrollBars } from './followScrollBars'

let stop: (() => void) | undefined

afterEach(() => {
  stop?.()
  stop = undefined
  delete document.documentElement.dataset['scrollBars']
})

const readMark = () => document.documentElement.getAttribute('data-scroll-bars')

describe('followScrollBars', () => {
  it('marks the root of the page at once', () => {
    stop = followScrollBars(
      () => 'auto',
      () => 'linux',
    )

    expect(readMark()).toBe('numen')
  })

  it('marks the root again when the setting changes', async () => {
    const setting = ref('auto')
    stop = followScrollBars(
      () => setting.value,
      () => 'linux',
    )

    setting.value = 'system'
    await nextTick()

    expect(readMark()).toBe('system')
  })

  it('marks the root again when the platform is read after the start', async () => {
    const platform = ref<WindowPlatform>('windows')
    stop = followScrollBars(
      () => 'auto',
      () => platform.value,
    )
    expect(readMark()).toBe('system')

    platform.value = 'linux'
    await nextTick()

    expect(readMark()).toBe('numen')
  })

  it('leaves the root as it is after the stop', async () => {
    const setting = ref('numen')
    stop = followScrollBars(
      () => setting.value,
      () => 'linux',
    )
    stop()

    setting.value = 'system'
    await nextTick()

    expect(readMark()).toBe('numen')
  })
})
