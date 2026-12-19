/**
 * The settings tab lists the views the plugins registered for the page "Identity and licenses": the
 * declared views of that page, in the order of the plugins, that the frontend of the plugin registered,
 * whether or not the backend of the plugin runs. Every value here is invented.
 */
import { describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import type { PluginFieldsHost } from '@/features/plugin-settings'
import { createSettingsStore, SETTINGS_WORDS } from '@/entities/settings'
import type { WindowTabs } from '@/entities/tab'
import type { MessageLog } from '@/shared/model/notices/messages'
import { WORDS } from '@/shared/ui/words'
import { createAnsweredApi } from '@/testing/coreAnswers'
import { createWindowSettingsPart } from '@/testing/windowSettings'

const api = createAnsweredApi({})

const createPlugin = (
  id: string,
  views: readonly { id: string; page: string }[],
  isActive = true,
) => ({
  id,
  name: id,
  version: '1.0.0',
  description: '',
  isActive,
  isOffByDefault: false,
  capabilities: [],
  hasFrontend: true,
  hasBackend: false,
  readers: [],
  settingsViews: views.map((one) => ({ id: one.id, title: one.id, page: one.page })),
  settingGroups: [],
  contributions: [],
  settings: [],
})

const answerPlugins = (plugins: readonly ReturnType<typeof createPlugin>[]): void => {
  vi.spyOn(api.configuration.settings, 'getSettings').mockResolvedValue({
    written: '{}',
    version: 1n,
    path: '/numen.json',
    plugins: [...plugins],
    app: [],
    appGroups: [],
  })
}

const createSettings = async (
  registered: Readonly<Record<string, ReturnType<PluginFieldsHost['getSettingsViews']>>>,
  plugins: readonly ReturnType<typeof createPlugin>[],
) => {
  answerPlugins(plugins)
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
  return { plugin: part.configured.state.installation.plugin, refresh: rest.refresh }
}

describe('getIdentityViews of the installation', () => {
  const SUBSCRIPTION = { name: 'Subscription' }
  const VAULTS = { name: 'Vaults' }
  const CARD = { name: 'Card' }

  it('lists the registered views of the page of the identity in the order of the plugins', async () => {
    const { plugin } = await createSettings(
      {
        'a.sync': new Map([
          ['vaults', { component: VAULTS }],
          ['subscription', { component: SUBSCRIPTION }],
        ]),
        'b.cards': new Map([['card', { component: CARD }]]),
      },
      [
        createPlugin('a.sync', [
          { id: 'vaults', page: '' },
          { id: 'subscription', page: 'identity' },
        ]),
        createPlugin('b.cards', [{ id: 'card', page: 'identity' }]),
      ],
    )

    expect(plugin.getIdentityViews()).toStrictEqual([
      { pluginId: 'a.sync', pluginName: 'a.sync', id: 'subscription', component: SUBSCRIPTION },
      { pluginId: 'b.cards', pluginName: 'b.cards', id: 'card', component: CARD },
    ])
  })

  it('leaves out a declared view the plugin did not register', async () => {
    const { plugin } = await createSettings({ 'a.sync': new Map() }, [
      createPlugin('a.sync', [{ id: 'subscription', page: 'identity' }]),
    ])

    expect(plugin.getIdentityViews()).toStrictEqual([])
  })

  it('lists nothing while no plugin declares a view of the page', async () => {
    const { plugin } = await createSettings(
      { 'a.sync': new Map([['vaults', { component: VAULTS }]]) },
      [createPlugin('a.sync', [{ id: 'vaults', page: '' }])],
    )

    expect(plugin.getIdentityViews()).toStrictEqual([])
  })

  it('lists the view of a plugin whose backend is stopped, as it is on a device without an identity', async () => {
    const { plugin } = await createSettings(
      { 'a.sync': new Map([['subscription', { component: SUBSCRIPTION }]]) },
      [createPlugin('a.sync', [{ id: 'subscription', page: 'identity' }], false)],
    )

    expect(plugin.getIdentityViews()).toStrictEqual([
      { pluginId: 'a.sync', pluginName: 'a.sync', id: 'subscription', component: SUBSCRIPTION },
    ])
  })

  it('keeps the view while the identity is deleted and created again', async () => {
    const declared = [{ id: 'subscription', page: 'identity' }]
    const listed = [
      { pluginId: 'a.sync', pluginName: 'a.sync', id: 'subscription', component: SUBSCRIPTION },
    ]
    const settings = await createSettings(
      { 'a.sync': new Map([['subscription', { component: SUBSCRIPTION }]]) },
      [createPlugin('a.sync', declared)],
    )
    expect(settings.plugin.getIdentityViews()).toStrictEqual(listed)

    answerPlugins([createPlugin('a.sync', declared, false)])
    await settings.refresh()
    expect(settings.plugin.getIdentityViews()).toStrictEqual(listed)

    answerPlugins([createPlugin('a.sync', declared)])
    await settings.refresh()
    expect(settings.plugin.getIdentityViews()).toStrictEqual(listed)
  })
})
