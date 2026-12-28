/**
 * The settings tab opened at the page "Identity and licenses", as a plugin asks for it with the value
 * `page` of app:settings.open.
 */
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import { flushPromises, mount } from '@vue/test-utils'
import type { LicenseInfo } from '@/entities/license'
import type { WindowHandle } from '@/entities/tab'
import { createInstallation, createSettingsState } from '@/testing/settings/installation'
import { useSettingsTabKind } from '../model/useSettingsTabKind'
import { t } from '@/shared/lib/t'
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
    const settings = useSettingsTabKind(SettingsTab, handle, createInstallation(), vi.fn())

    settings.openSettings({ pluginId: 'identity' })
    const tab = mount(SettingsTab, { props: { state: settings.state }, attachTo: document.body })
    await flushPromises()

    expect(opened).toStrictEqual(['settings'])
    const current = tab.get('nav[aria-label="Path"] [aria-current="page"]')
    expect(current.text()).toBe(t('settings.identityAndLicenses'))
    tab.unmount()
  })
})

describe('the home of the settings', () => {
  it('loads the licenses and marks the row "Identity and licenses" with their titles', async () => {
    const sync: LicenseInfo = {
      id: 'numen.sync',
      title: 'Invented Sync',
      contributors: [],
      providers: [],
      status: 'inactive',
      isActive: false,
      hasKey: false,
      keyHint: '',
      activeProvider: '',
      instanceName: '',
      expiresUnixMs: 0,
      verifiedUnixMs: 0,
    }
    const load = vi.fn(() => Promise.resolve())
    const installation = createInstallation({
      licenses: {
        list: ref([sync]),
        load,
        watch: vi.fn(() => Promise.resolve()),
        activate: vi.fn(),
        deactivate: vi.fn(),
      },
    })
    const tab = mount(SettingsTab, {
      props: { state: createSettingsState(installation) },
      attachTo: document.body,
    })
    await flushPromises()

    expect(load).toHaveBeenCalledOnce()
    expect(tab.get('.navigation-row__mark').text()).toBe('Invented Sync')
    tab.unmount()
  })

  it('loads and watches the licenses once while the page "Identity and licenses" is open', async () => {
    const load = vi.fn(() => Promise.resolve())
    const watch = vi.fn(() => Promise.resolve())
    const installation = createInstallation({
      licenses: { list: ref([]), load, watch, activate: vi.fn(), deactivate: vi.fn() },
    })
    const tab = mount(SettingsTab, {
      props: {
        state: createSettingsState(installation, {
          initialPluginId: ref<string | null>('identity'),
        }),
      },
      attachTo: document.body,
    })
    await flushPromises()

    expect(load).toHaveBeenCalledOnce()
    expect(watch).toHaveBeenCalledOnce()
    tab.unmount()
  })
})
