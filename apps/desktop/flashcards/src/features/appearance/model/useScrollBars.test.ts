/**
 * The window marks the root of the page with the scroll bars the setting names on its platform,
 * reads the setting when it mounts and again when the settings change.
 */
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { defineComponent, h, ref } from 'vue'
import { afterEach, describe, expect, it } from 'vitest'
import type { WindowPlatform } from '@numen/workbench'
import { createCoreHandlerTransport } from '@numen/core-client/testing'
import { createWindowClients } from '@/shared/api/clients'
import { createScrollBarsSource } from '../api/scrollBars'
import { useScrollBars } from './useScrollBars'

const inForce = (scrollBars: string) => ({
  settingsJson: JSON.stringify({ v: 1, app: { appearance: { scrollBars } } }),
})

let wrapper: VueWrapper | undefined

afterEach(() => {
  wrapper?.unmount()
  wrapper = undefined
  document.documentElement.removeAttribute('data-scroll-bars')
})

function mountScrollBars(
  getSettings: () => object,
  watchSettings: (signal: AbortSignal) => AsyncGenerator<object>,
  platform: WindowPlatform,
) {
  const clients = createWindowClients(
    createCoreHandlerTransport({
      getSettings,
      watchSettings: (_request: unknown, context: { signal: AbortSignal }) =>
        watchSettings(context.signal),
    }),
  )
  wrapper = mount(
    defineComponent({
      setup() {
        useScrollBars(
          createScrollBarsSource(clients.settingsService, () => new Promise<void>(() => undefined)),
          { platform: ref(platform) },
        )
        return () => h('div')
      },
    }),
  )
}

const readMark = () => document.documentElement.getAttribute('data-scroll-bars')

const opening = async function* () {
  yield { changed: [] }
}

describe('the scroll bars of the window', () => {
  it('are thin on Linux where the setting is Auto', async () => {
    mountScrollBars(() => inForce('auto'), opening, 'linux')
    await flushPromises()

    expect(readMark()).toBe('numen')
  })

  it('are the ones the setting names, whatever the platform', async () => {
    mountScrollBars(() => inForce('system'), opening, 'linux')
    await flushPromises()

    expect(readMark()).toBe('system')
  })

  it('follow the setting when the settings change', async () => {
    let stored = 'auto'
    let change: () => void = () => undefined
    mountScrollBars(
      () => inForce(stored),
      async function* (signal) {
        yield { changed: [] }
        await new Promise<void>((resolve) => {
          change = resolve
          signal.addEventListener('abort', () => resolve())
        })
        yield { changed: [{ keyPath: ['app', 'appearance', 'scrollBars'], value: '"numen"' }] }
      },
      'darwin',
    )
    await flushPromises()
    expect(readMark()).toBe('system')
    stored = 'numen'

    change()
    await flushPromises()

    expect(readMark()).toBe('numen')
  })
})
