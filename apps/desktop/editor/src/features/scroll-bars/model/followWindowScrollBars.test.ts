/**
 * The window marks the root of the page with the scroll bars the setting names on its platform, and
 * follows a write of the setting. The settings come through the real store over the transport of a
 * test core.
 */
import { afterEach, describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import type { WindowPlatform } from '@numen/workbench'
import { createSettingsStore, SETTINGS_WORDS, type PluginSettingInfo } from '@/entities/settings'
import { createSettingsCoreApi } from '@/testing/settingsWire'
import { followWindowScrollBars } from './followWindowScrollBars'

const OPTIONS = [
  { value: 'auto', title: 'Auto', detail: '' },
  { value: 'numen', title: 'Thin', detail: '' },
  { value: 'system', title: 'System', detail: '' },
]

const DECLARATION: readonly PluginSettingInfo[] = [
  {
    key: 'appearance.scrollBars',
    type: 'enum',
    title: 'Scroll bars',
    description: '',
    default: 'auto',
    options: OPTIONS,
    activeOptions: OPTIONS,
    isShown: true,
  },
]

const createStore = (file: object) => {
  const api = createSettingsCoreApi({
    getSettings: () =>
      Promise.resolve({ written: JSON.stringify(file), path: '/numen.json', app: DECLARATION }),
    updateSettings: () => Promise.resolve(),
  })
  return createSettingsStore(api.configuration.settings, SETTINGS_WORDS, vi.fn())
}

const running: (() => void)[] = []

const startFollowing = async (file: object, platform: WindowPlatform) => {
  const store = createStore(file)
  await store.start()
  running.push(followWindowScrollBars(store, { platform: ref(platform) }))
  return store
}

const readMark = () => document.documentElement.getAttribute('data-scroll-bars')

afterEach(() => {
  while (running.length) running.pop()?.()
  document.documentElement.removeAttribute('data-scroll-bars')
})

describe('the scroll bars of the window', () => {
  it('are thin on Linux where the setting is left at Auto', async () => {
    await startFollowing({}, 'linux')

    expect(readMark()).toBe('numen')
  })

  it('are the system ones on macOS where the setting is left at Auto', async () => {
    await startFollowing({}, 'darwin')

    expect(readMark()).toBe('system')
  })

  it('are the ones the file names, whatever the platform', async () => {
    await startFollowing({ app: { appearance: { scrollBars: 'numen' } } }, 'windows')

    expect(readMark()).toBe('numen')
  })

  it('follow a choice written in the settings at once', async () => {
    const store = await startFollowing({}, 'linux')

    await store.write.writeSetting(['app', 'appearance', 'scrollBars'], 'system')

    await vi.waitFor(() => expect(readMark()).toBe('system'))
  })
})
