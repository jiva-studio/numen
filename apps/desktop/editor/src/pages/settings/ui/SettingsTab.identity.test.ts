/**
 * The settings tab opened at the page "Identity and licenses", as a plugin asks for it with the value
 * `page` of app:settings.open.
 */
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import type { WindowHandle } from '@/entities/tab'
import { createInstallation } from '@/testing/settings/installation'
import { useSettingsTabKind } from '../useSettingsTabKind'
import { WORDS as words } from '../words'
import SettingsTab from './SettingsTab.vue'

beforeEach(() => {
  vi.stubGlobal(
    'ResizeObserver',
    class {
      observe = vi.fn()
      unobserve = vi.fn()
      disconnect = vi.fn()
    },
  )
})

afterEach(() => {
  vi.unstubAllGlobals()
})

describe('the settings opened at the page identity', () => {
  it('show the page "Identity and licenses"', async () => {
    const opened: string[] = []
    const handle = {
      openTab: async (kind: string) => {
        opened.push(kind)
        return kind
      },
    } as unknown as WindowHandle
    const settings = useSettingsTabKind(handle, createInstallation(), vi.fn())

    settings.openSettings({ pluginId: 'identity' })
    const tab = mount(SettingsTab, { props: { state: settings.state }, attachTo: document.body })
    await flushPromises()

    expect(opened).toStrictEqual(['settings'])
    const current = tab.get('nav[aria-label="Path"] [aria-current="page"]')
    expect(current.text()).toBe(words.identityAndLicenses)
    tab.unmount()
  })
})
