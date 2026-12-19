/**
 * The row "Identity and licenses" on the home of the settings names each paid product the page shows: a
 * plugin that registers a view on the page, as Sync does with its subscription, and a declared license.
 */
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import { flushPromises, mount } from '@vue/test-utils'
import type { PluginFieldsHost } from '@/features/plugin-settings'
import { createSettingsStore, SETTINGS_WORDS } from '@/entities/settings'
import type { WindowTabs } from '@/entities/tab'
import type { MessageLog } from '@/shared/model/notices/messages'
import { WORDS } from '@/shared/ui/words'
import { createAnsweredApi } from '@/testing/coreAnswers'
import { createWindowSettingsPart } from '@/testing/windowSettings'
import SettingsTab from './SettingsTab.vue'

const SYNC = {
  id: 'md.numen.tools.sync',
  name: 'Numen Sync',
  version: '1.0.0',
  description: 'Synchronizes your vaults across devices',
  isActive: true,
  isOffByDefault: false,
  capabilities: [],
  hasFrontend: true,
  hasBackend: true,
  readers: [],
  settingsViews: [
    { id: 'vaults', title: 'Synced vaults', tab: 'sync' },
    { id: 'subscription', title: 'Subscription', page: 'identity' },
  ],
  settingGroups: [],
  contributions: [],
  settings: [],
}

const SUBSCRIPTION = { name: 'Subscription' }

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

const openSettings = async (
  registered: Readonly<Record<string, ReturnType<PluginFieldsHost['getSettingsViews']>>>,
) => {
  const api = createAnsweredApi({})
  vi.spyOn(api.configuration.settings, 'getSettings').mockResolvedValue({
    written: '{}',
    version: 1n,
    path: '/numen.json',
    plugins: [SYNC],
    app: [],
    appGroups: [],
  })
  const rest = createSettingsStore(api.configuration.settings, SETTINGS_WORDS, vi.fn())
  const part = createWindowSettingsPart({
    api,
    rest,
    words: WORDS,
    log: { getWriter: () => vi.fn() } as unknown as MessageLog,
    windowTabs: { handle: { openTab: vi.fn(() => Promise.resolve('')) } } as unknown as WindowTabs,
    onSizeChanged: vi.fn(),
    getSettingsViews: (pluginId) => registered[pluginId] ?? new Map(),
    getPlatform: () => 'linux',
    health: {
      items: ref([]),
      commands: { getIds: () => [], run: vi.fn(() => Promise.resolve('')) },
      isPluginEnabled: () => true,
    },
  })
  await rest.refresh()
  const tab = mount(SettingsTab, {
    props: { state: part.configured.state },
    attachTo: document.body,
  })
  await flushPromises()
  return tab
}

describe('the row "Identity and licenses" on the home of the settings', () => {
  it('names the plugin whose view is on the page, with no license declared', async () => {
    const tab = await openSettings({
      'md.numen.tools.sync': new Map([['subscription', { component: SUBSCRIPTION }]]),
    })

    expect(tab.findAll('.navigation-row__mark').map((one) => one.text())).toStrictEqual([
      'Numen Sync',
    ])
    tab.unmount()
  })

  it('shows no mark while the plugin has not registered its view of the page', async () => {
    const tab = await openSettings({ 'md.numen.tools.sync': new Map() })

    expect(tab.findAll('.navigation-row__mark')).toStrictEqual([])
    tab.unmount()
  })
})
