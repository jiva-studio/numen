import { describe, expect, it, vi } from 'vitest'
import { defineComponent, h, onScopeDispose } from 'vue'
import { VAULT_SUMMARY, openExternalUrl } from '@numen/plugin-host'
import { createCoreTransport, createMockManifest } from '@numen/core-client/testing'
import type { BackgroundTaskHost, VaultsHost, WindowHost } from '@numen/plugin-host'
import { TARGET } from '@/shared/lib/window'
import { createNoticeQueue } from '@numen/workbench'
import { createPluginConnectionFinder, createWindowCommands } from '@/entities/plugin'
import { createWindowTabs } from '@/entities/tab'
import { createWindowRelations } from '@/entities/vault'
import { createWindowClients } from '@/shared/api/clients'
import { createShellHost as createHost } from './host'

/** The clients of a window whose core answers no call. */
const clients = createWindowClients(createCoreTransport({}))

const createShellHost = (
  services: Parameters<typeof createHost>[0]['services'] = {},
  getPlatform?: () => 'windows' | 'darwin',
) => {
  const tabs = createWindowTabs()
  const notices = createNoticeQueue()
  const host = createHost({
    relations: createWindowRelations(clients.notes),
    getConnections: createPluginConnectionFinder(clients.connectionCalls),
    tabs,
    notices,
    services,
    frame: {
      openExternal: (href) => openExternalUrl(href, async () => undefined),
      ...(getPlatform ? { getPlatform } : {}),
    },
  })
  return {
    ...host,
    notices,
    tab: tabs.tab,
    openTab: tabs.openTab,
    closeTab: tabs.closeTab,
  }
}

const NOTHING = { dispose: () => undefined }

const createMockVaultsHost = (switched: string[] = []): VaultsHost => ({
  getState: () => ({ vaults: [], current: null }),
  watch: () => NOTHING,
  switchTo: async (id) => {
    switched.push(id)
  },
})

const createMockWindowHost = (): WindowHost => ({
  getState: () => ({ isMaximized: false, isFullscreen: false }),
  watch: () => NOTHING,
  minimize: () => undefined,
  toggleMaximize: () => undefined,
  close: () => undefined,
})

const createMockBackgroundTaskHost = (): BackgroundTaskHost => ({
  watch: () => NOTHING,
  cancel: async () => undefined,
  retry: () => undefined,
  dismiss: () => undefined,
  runAction: () => undefined,
})

const withVault = (id: string) =>
  createMockManifest(id, {
    name: id,
    permissions: ['vault:read', 'vault:write', 'link:open'],
    viewCapabilities: [VAULT_SUMMARY],
    tabKinds: ['review'],
    readers: ['document'],
    commands: ['open'],
    settingsViews: ['floor'],
    capabilities: ['tools'],
  })

describe('createShellHost', () => {
  it('gives a plugin the platform of the window, not the one the user agent names', () => {
    vi.stubGlobal('navigator', {
      ...navigator,
      userAgent: 'Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)',
    })
    let platform: 'windows' | 'darwin' = 'windows'
    const { host } = createShellHost({}, () => platform)
    const context = host.createContext('md.numen.example', withVault('md.numen.example'))
    vi.unstubAllGlobals()

    expect(context.plugin.identity.app.platform).toBe('windows')
    platform = 'darwin'
    expect(context.plugin.identity.app.platform).toBe('darwin')
  })

  it('gives a plugin Windows where the window gives no platform, as the frame does without the runtime', () => {
    expect(
      createShellHost().host.createContext('md.numen.example', withVault('md.numen.example')).plugin
        .identity.app.platform,
    ).toBe('windows')
  })

  it('activates a plugin in the window of the cards target', () => {
    const { host } = createShellHost()

    expect(
      host.createContext('md.numen.example', withVault('md.numen.example')).plugin.identity.target,
    ).toBe(TARGET)
  })

  it('gives every plugin the commands, the vaults and the window the window offers', () => {
    const services = {
      commands: createWindowCommands(),
      vaults: createMockVaultsHost(),
      window: createMockWindowHost(),
      backgroundTasks: createMockBackgroundTaskHost(),
    }
    const { host } = createShellHost(services)

    const bar = host.createContext('org.example.ledger', withVault('org.example.ledger'))
    const cards = host.createContext('md.numen.cards', withVault('md.numen.cards'))

    expect(bar.host.vault.vaults?.getState()).toStrictEqual(services.vaults.getState())
    expect(cards.host.vault.vaults?.getState()).toStrictEqual(services.vaults.getState())
    expect(bar.host.ui.window?.getState()).toStrictEqual(services.window.getState())
    expect(cards.host.ui.commands?.getIds()).toStrictEqual(services.commands.getIds())
    const watch = vi.spyOn(services.backgroundTasks, 'watch')
    cards.host.work.backgroundTasks?.watch(() => undefined)
    expect(watch).toHaveBeenCalledOnce()
    expect(cards.host.work.connections).toBeDefined()
  })

  it('refuses the vaults to a plugin without vault:read and switching to one without vault:manage', async () => {
    const switched: string[] = []
    const vaults = createMockVaultsHost(switched)
    const { host } = createShellHost({ vaults })
    const noGrants = host.createContext(
      'org.example.bare',
      createMockManifest('org.example.bare', { name: 'Bare' }),
    )
    const reader = host.createContext('org.example.reader', withVault('org.example.reader'))

    expect(() => noGrants.host.vault.vaults?.getState()).toThrowError('vault:read')
    await expect(reader.host.vault.vaults?.switchTo('roots')).rejects.toThrowError('vault:manage')
    expect(switched).toStrictEqual([])
  })

  it('gives a plugin no vaults and no window where the window offers none', () => {
    const context = createShellHost().host.createContext(
      'org.example.ledger',
      withVault('org.example.ledger'),
    )

    expect(context.host.vault.vaults).toBeUndefined()
    expect(context.host.ui.window).toBeUndefined()
    expect(context.host.work.backgroundTasks).toBeUndefined()
  })

  it('exposes the view a plugin places in the titleBar slot', () => {
    const { host, views } = createShellHost()
    const manifest = {
      id: 'org.example.ledger',
      name: 'Ledger bar',
      version: '1.0.0',
      contributes: { slots: [{ slot: 'titleBar', placed: { case: 'view', value: 'bar' } }] },
    } as unknown as Parameters<typeof host.createContext>[1]
    const context = host.createContext('org.example.ledger', manifest)
    context.plugin.register.addSlotView({ id: 'bar', component: {} })

    expect(views.titleBar.value?.pluginId).toBe('org.example.ledger')
  })

  it('provides no-op capabilities and opens external web URLs', async () => {
    const { host } = createShellHost()
    const context = host.createContext('md.numen.example', withVault('md.numen.example'))
    const openSpy = vi.spyOn(window, 'open').mockImplementation(() => null)

    context.plugin.register
      .addReader?.({ id: 'document', title: 'Document', component: {} })
      .dispose()
    context.plugin.register.addCommand?.({ id: 'open' } as never).dispose()
    context.plugin.register.addSettingsView?.({ id: 'floor', component: {} }).dispose()
    expect(context.plugin.settings.get?.('key')).toBeUndefined()
    context.plugin.settings.onChange?.('key', () => undefined).dispose()
    context.host.events.onVaultChange?.(() => undefined).dispose()
    context.host.events.onFileSelect?.(() => undefined).dispose()
    expect(context.host.events.emitVaultChange?.({} as never)).toBeUndefined()
    expect(context.host.events.emitFileSelect?.({} as never)).toBeUndefined()

    const externalResult = await context.plugin.identity.openExternal?.('https://example.test')
    expect(externalResult?.ok).toBe(true)
    expect(openSpy).toHaveBeenCalledWith('https://example.test', '_blank')
    openSpy.mockRestore()
  })

  it("draws what a plugin shows and the work it does in the window's one list", () => {
    const { host, notices } = createShellHost()
    const context = host.createContext('md.numen.example', withVault('md.numen.example'))

    context.host.ui.notices.show('Could not save the deck.', 'error')
    context.host.ui.notices.show('Saved.')
    context.host.ui.notices.setTasks([
      { id: 'index', label: 'Reading the vault', done: 2, total: 5 },
    ])

    expect(notices.notices.value.map((one) => [one.text, one.severity])).toEqual([
      ['Reading the vault', undefined],
      ['Could not save the deck.', 'error'],
      ['Saved.', 'info'],
    ])
    expect(notices.notices.value[0]).toMatchObject({ done: 2, total: 5, isWorking: true })
  })
})

describe('the tab of the window', () => {
  /** A kind that opens on a vault, keeping what it was opened on and when it was released. */
  const createKind = () => {
    const released: string[] = []
    const destroyed: string[] = []
    const registration = {
      kind: 'review',
      component: {},
      placement: { pane: 'main' as const, order: 0 },
      open: (vault: string, id: string) => {
        onScopeDispose(() => released.push(id))
        return { vault, id }
      },
      onDestroy: (_: unknown, id: string) => destroyed.push(id),
      onKeyPress: (_: unknown, event: KeyboardEvent) => event.key === 'Escape',
    }
    return { registration, released, destroyed }
  }

  it('closes the tab a plugin names, which takes the window back to its vaults', () => {
    const { host, tab, openTab } = createShellHost()
    const { registration, released, destroyed } = createKind()
    const context = host.createContext('md.numen.cards', withVault('md.numen.cards'))
    context.plugin.register.addTabKind(registration)
    openTab('roots')
    const id = tab.value!.id

    context.host.tabs.close?.('another')
    expect(tab.value?.id).toBe(id)

    context.host.tabs.close?.(id)
    expect(tab.value).toBeNull()
    expect(released).toStrictEqual([id])
    expect(destroyed).toStrictEqual([id])
  })

  it('closes the tab of a plugin that is disposed, and of no other', () => {
    const { host, tab, openTab } = createShellHost()
    const cardsContext = host.createContext('md.numen.cards', withVault('md.numen.cards'))
    cardsContext.plugin.register.addTabKind(createKind().registration)
    host.createContext('md.numen.other', withVault('md.numen.other'))
    openTab('roots')

    host.disposePlugin('md.numen.other')
    expect(tab.value).not.toBeNull()

    host.disposePlugin('md.numen.cards')
    expect(tab.value).toBeNull()
  })

  it("draws a view a plugin declares into the window's own element", () => {
    const { host, views } = createShellHost()
    host
      .createContext(
        'md.numen.views.flashcards.studio',
        withVault('md.numen.views.flashcards.studio'),
      )
      .plugin.register.addView({
        capability: VAULT_SUMMARY,
        component: defineComponent({
          props: { context: { type: Object, required: true } },
          setup: (props) => () => h('b', (props.context as { vault: string }).vault),
        }),
      })
    const row = document.createElement('span')

    const view = views.mountView(VAULT_SUMMARY, row, { vault: 'roots' })
    expect(row.textContent).toBe('roots')

    view.dispose()
    expect(row.textContent).toBe('')
    expect(() => views.mountView('note-editor', row, {})).toThrowError(TARGET)
  })
})

describe('the relationships of the window', () => {
  it('refuses a plugin without vault:read the wikilinks of a text', async () => {
    const context = createShellHost().host.createContext(
      'md.numen.example',
      createMockManifest('md.numen.example', { name: 'Example', permissions: [] }),
    )

    await expect(context.host.vault.relations?.resolveLinks('[[Garden]]')).rejects.toThrow(
      /vault:read/,
    )
  })
})
