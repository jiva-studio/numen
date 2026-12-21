/**
 * What the host answers about the registrations of its plugins: which command an id runs, the
 * editor a kind is opened as, and a registration replaced under the same id.
 */
import { describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { computed, h, type Component } from 'vue'
import { createMockManifest } from '@numen/core-client/testing'
import { APP_COMMAND_OWNER } from '../commandId'
import { disposePluginEntry } from './registry'
import { STUB_COMPONENT } from '../testing/stubComponent'
import type { AnyTabKind } from '../tab-kinds'
import { createTestPluginHost, type TestHostDeps } from '../testing/hostDeps'

const createDeps = (more: Partial<TestHostDeps> = {}): TestHostDeps => ({
  target: 'desktop.notes',
  registerKind: vi.fn(() => vi.fn()),
  registerExtensionReader: vi.fn(() => vi.fn()),
  openTab: vi.fn(async () => 'tab-1'),
  ...more,
})

const declaring = (pluginId: string) =>
  createMockManifest(pluginId, {
    permissions: ['vault:read'],
    commands: ['count', `${pluginId}.count`],
    handlers: ['app:file.createText'],
    readers: ['pdf', 'reader:bin', 'unprefixed', 'raw', 'none', `${pluginId}.reader`],
    tabKinds: ['custom', 'sample', `${pluginId}.kind`],
    settingsViews: ['floor'],
  })

const COMPONENT_A = { name: 'A', render: () => h('p', 'A') }
const COMPONENT_B = { name: 'B', render: () => h('p', 'B') }

type TestHost = ReturnType<typeof createTestPluginHost>

/** The text the registered settings view of the plugin draws under the id `floor`. */
const drawSettingsView = (host: TestHost, pluginId: string): string => {
  const view = host.registered.getRegisteredSettingsViews(pluginId).get('floor')
  if (view === undefined) return ''
  const wrapper = mount(view.component as Component)
  const text = wrapper.text()
  wrapper.unmount()
  return text
}

describe('a command run by its id', () => {
  it('is found under its full id, and nothing else is', async () => {
    const host = createTestPluginHost(
      createDeps({
        getCommandDeclarations: () => [
          {
            pluginId: 'sample.plugin',
            id: 'count',
            title: 'Count',
          },
        ],
      }),
    )
    const handler = vi.fn()
    host.lifecycle
      .createContext('sample.plugin', declaring('sample.plugin'))
      .plugin.register.addCommand({ id: 'count', handler })
    const note = {
      path: 'Notes/One.md',
      title: 'One',
      type: 'note' as const,
      isFolder: false,
      others: [],
      tab: '',
    }

    expect(host.commands.hasCommand('sample.plugin:count')).toBe(true)
    expect(host.commands.hasCommand('count')).toBe(false)
    expect(host.commands.hasCommand('xxxxxxxcount')).toBe(false)
    expect(host.commands.hasCommand('other')).toBe(false)
    expect(await host.commands.executeCommand('sample.plugin:count', note)).toBe(true)
    expect(await host.commands.executeCommand('other', note)).toBe(false)
    expect(handler).toHaveBeenCalledOnce()
  })
})

describe('registrations of a plugin', () => {
  it('leaves the registrations of other plugins when one plugin is disposed', async () => {
    const host = createTestPluginHost(
      createDeps({
        getCommandDeclarations: () => [
          { pluginId: 'first.plugin', id: 'first.plugin.count', title: 'First' },
          { pluginId: 'second.plugin', id: 'second.plugin.count', title: 'Second' },
        ],
        getHandlerDeclarations: () => [
          {
            pluginId: 'first.plugin',
            command: 'app:file.createText',
            title: 'First H',
            hasItems: false,
          },
          {
            pluginId: 'second.plugin',
            command: 'app:file.createText',
            title: 'Second H',
            hasItems: false,
          },
        ],
      }),
    )
    const handler = vi.fn()
    const vaultCalls: string[] = []
    const fileCalls: string[] = []
    for (const pluginId of ['first.plugin', 'second.plugin']) {
      host.lifecycle.registerManifest(pluginId, declaring(pluginId))
      const ctx = host.lifecycle.createContext(pluginId)
      ctx.plugin.register.addCommand({ id: `${pluginId}.count`, handler })
      ctx.plugin.register.addCommand({
        id: 'app:file.createText',
        handler: vi.fn(),
        listItems: () => [{ id: 'item', title: pluginId }],
      })
      ctx.plugin.register.addReader({
        id: `${pluginId}.reader`,
        title: pluginId,
        component: STUB_COMPONENT,
      })
      ctx.plugin.register.addTabKind({ kind: `${pluginId}.kind`, component: {} })
      ctx.host.events.onVaultChange(() => {
        vaultCalls.push(pluginId)
      })
      ctx.host.events.onFileSelect(() => {
        fileCalls.push(pluginId)
      })
    }

    host.lifecycle.markPluginStarting('first.plugin')
    host.lifecycle.disposePlugin('first.plugin')

    expect(host.commands.getPaletteCommands().map((one) => one.id)).toStrictEqual([
      'second.plugin:second.plugin.count',
    ])
    expect(
      await host.commands.listCommandItems('app:file.createText', {
        path: 'a.md',
        title: 'a',
        isFolder: false,
        others: [],
        tab: '',
      }),
    ).toStrictEqual([{ id: 'second.plugin:item', title: 'second.plugin', group: 'second.plugin' }])
    host.contextHost.events.emitVaultChange(APP_COMMAND_OWNER, { vaultPath: '/v' })
    host.contextHost.events.emitFileSelect('second.plugin', { path: 'a.md' })
    await new Promise((r) => setTimeout(r, 0))
    expect(vaultCalls).toStrictEqual(['second.plugin'])
    expect(fileCalls).toStrictEqual(['second.plugin'])

    expect(host.registered.getRegisteredCommands().map((one) => one.id)).toStrictEqual([
      'second.plugin.count',
    ])
    expect(host.registered.getRegisteredReaders().map((one) => one.title)).toStrictEqual([
      'second.plugin',
    ])
    expect(host.registered.getRegisteredTabKinds().map((one) => one.kind)).toStrictEqual([
      'second.plugin.kind',
    ])
    expect(
      host.lifecycle.createContext('first.plugin').plugin.identity.hasPermission?.('vault:read'),
    ).toBe(false)
  })

  it('disposes orphan entries across all registries on disposeAll', () => {
    const host = createTestPluginHost(createDeps())
    host.contextHost.registration.registerReader('orphan.reader', {
      id: 'r1',
      component: STUB_COMPONENT,
    })
    host.contextHost.registration.registerTabKind('orphan.tab', {
      kind: 't1',
      component: STUB_COMPONENT,
    })
    host.contextHost.registration.registerCommand('orphan.cmd', { id: 'c1', handler: vi.fn() })
    host.contextHost.registration.registerSettingsView('orphan.settings', {
      id: 's1',
      component: {},
    })
    host.contextHost.registration.registerCommand('orphan.handler', {
      id: 'app:file.createText',
      handler: vi.fn(),
    })
    host.slotViews.registerSlotView('orphan.slot', 'statusBar.right', {
      id: 'v1',
      component: {},
    })

    expect(host.registered.getRegisteredReaders()).toHaveLength(1)
    expect(host.registered.getRegisteredTabKinds()).toHaveLength(1)
    expect(host.registered.getRegisteredCommands()).toHaveLength(1)
    expect(host.registered.getRegisteredSettingsViews('orphan.settings').size).toBe(1)
    expect(host.slotViews.views.value).toHaveLength(1)

    host.lifecycle.disposeAll()

    expect(host.registered.getRegisteredReaders()).toHaveLength(0)
    expect(host.registered.getRegisteredTabKinds()).toHaveLength(0)
    expect(host.registered.getRegisteredCommands()).toHaveLength(0)
    expect(host.registered.getRegisteredSettingsViews('orphan.settings').size).toBe(0)
    expect(host.slotViews.views.value).toHaveLength(0)
    expect(() =>
      host.contextHost.registration.registerCommand('orphan.handler', {
        id: 'app:file.createText',
        handler: vi.fn(),
      }),
    ).not.toThrow()

    expect(() =>
      disposePluginEntry('none', {
        registry: {
          listeners: { vault: new Set(), file: new Set() },
          kinds: { readers: new Map(), tabKinds: new Map() },
          commands: { value: new Map() },
          handlers: { value: new Map() },
          settingsViews: { value: new Map() },
          plugins: {
            contexts: new Map(),
            manifests: new Map(),
            contextManifests: { value: new Map() },
            activated: { value: new Set() },
            starting: { value: new Set() },
            disposed: new Set(),
          },
          reportedIssues: new Set(),
        },
      }),
    ).not.toThrow()
  })
})

describe('the settings views of a plugin', () => {
  it('are the registrations of that plugin, by view id', () => {
    const host = createTestPluginHost(createDeps())
    host.lifecycle
      .createContext('first.plugin', declaring('first.plugin'))
      .plugin.register.addSettingsView({ id: 'floor', component: COMPONENT_A })
    host.lifecycle
      .createContext('second.plugin', declaring('second.plugin'))
      .plugin.register.addSettingsView({ id: 'floor', component: COMPONENT_B })

    expect([...host.registered.getRegisteredSettingsViews('first.plugin').keys()]).toStrictEqual([
      'floor',
    ])
    expect(drawSettingsView(host, 'first.plugin')).toBe('A')
    expect(drawSettingsView(host, 'second.plugin')).toBe('B')
    expect(host.registered.getRegisteredSettingsViews('missing.plugin').size).toBe(0)
  })

  it('re-evaluate a computed when a view is registered or disposed', () => {
    const host = createTestPluginHost(createDeps())
    const ctx = host.lifecycle.createContext('sample.plugin', declaring('sample.plugin'))
    const count = computed(() => host.registered.getRegisteredSettingsViews('sample.plugin').size)

    expect(count.value).toBe(0)
    const disposable = ctx.plugin.register.addSettingsView({ id: 'floor', component: {} })
    expect(count.value).toBe(1)
    disposable.dispose()
    expect(count.value).toBe(0)
  })

  it('stay when the registration they replaced is disposed', () => {
    const host = createTestPluginHost(createDeps())
    const ctx = host.lifecycle.createContext('sample.plugin', declaring('sample.plugin'))
    const first = ctx.plugin.register.addSettingsView({ id: 'floor', component: COMPONENT_A })
    ctx.plugin.register.addSettingsView({ id: 'floor', component: COMPONENT_B })

    first.dispose()

    expect(drawSettingsView(host, 'sample.plugin')).toBe('B')
  })

  it('are drawn with the stylesheet of their plugin, until they are taken away', () => {
    const host = createTestPluginHost(createDeps())
    host.slotViews.styles.register(
      'org.example.ledger',
      '/plugins/org.example.ledger/dist/styles.css',
    )
    host.lifecycle
      .createContext('org.example.ledger', declaring('org.example.ledger'))
      .plugin.register.addSettingsView({ id: 'floor', component: COMPONENT_A })
    const view = host.registered.getRegisteredSettingsViews('org.example.ledger').get('floor')

    const wrapper = mount(view?.component as Component, { attachTo: document.body })

    const link = document.querySelector('link[data-plugin-id="org.example.ledger"]')
    expect(link?.getAttribute('href')).toBe('/plugins/org.example.ledger/dist/styles.css')
    expect(wrapper.text()).toBe('A')
    wrapper.unmount()
    expect(document.querySelector('link[data-plugin-id="org.example.ledger"]')).toBeNull()
  })

  it('are removed with the plugin and with the host', () => {
    const host = createTestPluginHost(createDeps())
    host.lifecycle
      .createContext('first.plugin', declaring('first.plugin'))
      .plugin.register.addSettingsView({ id: 'floor', component: {} })
    host.lifecycle
      .createContext('second.plugin', declaring('second.plugin'))
      .plugin.register.addSettingsView({ id: 'floor', component: {} })

    host.lifecycle.disposePlugin('first.plugin')
    expect(host.registered.getRegisteredSettingsViews('first.plugin').size).toBe(0)
    expect(host.registered.getRegisteredSettingsViews('second.plugin').size).toBe(1)

    host.lifecycle.disposeAll()
    expect(host.registered.getRegisteredSettingsViews('second.plugin').size).toBe(0)
  })
})

describe('the views the plugins place in a slot of a bar', () => {
  const manifest = (view: string): any => ({
    contributes: { slots: [{ slot: 'statusBar.right', placed: { case: 'view', value: view } }] },
  })
  const entries = [
    { pluginId: 'second.plugin', slot: 'statusBar.right', view: 'update' },
    { pluginId: 'first.plugin', slot: 'statusBar.right', view: 'update' },
  ]

  it('are the entries of the slot once registered, in the order of the plugins, reactively', () => {
    const host = createTestPluginHost(createDeps({ getSlotEntries: () => entries }))
    const viewKeys = computed(() =>
      host.slots.getEntries('statusBar.right').map((one) => (one.kind === 'view' ? one.key : '')),
    )

    expect(viewKeys.value).toStrictEqual([])
    host.lifecycle
      .createContext('second.plugin', manifest('update'))
      .plugin.register.addSlotView({ id: 'update', component: COMPONENT_B })
    host.lifecycle
      .createContext('first.plugin', manifest('update'))
      .plugin.register.addSlotView({ id: 'update', component: COMPONENT_A })

    expect(viewKeys.value).toStrictEqual(['first.plugin/view/update', 'second.plugin/view/update'])
  })

  it('are removed with the plugin and with the host', () => {
    const host = createTestPluginHost(createDeps({ getSlotEntries: () => entries }))
    host.lifecycle
      .createContext('first.plugin', manifest('update'))
      .plugin.register.addSlotView({ id: 'update', component: {} })
    host.lifecycle
      .createContext('second.plugin', manifest('update'))
      .plugin.register.addSlotView({ id: 'update', component: {} })

    host.lifecycle.disposePlugin('first.plugin')
    expect(
      host.slots.getEntries('statusBar.right').map((one) => one.kind === 'view' && one.pluginId),
    ).toStrictEqual(['second.plugin'])

    host.lifecycle.disposeAll()
    expect(host.slots.getEntries('statusBar.right')).toStrictEqual([])
  })
})

describe('a tab kind opened as the editor of a path', () => {
  const registerKind = (deps: TestHostDeps, unregReturn: (() => void) | undefined = vi.fn()) => {
    let open: (path: string, title?: string, options?: unknown) => void = vi.fn()
    const host = createTestPluginHost({
      ...deps,
      registerEditor: vi.fn((_kind, opener) => {
        open = opener
        return unregReturn as () => void
      }),
    })
    const sub = host.lifecycle
      .createContext('sample.plugin', declaring('sample.plugin'))
      .plugin.register.addTabKind({ kind: 'sample', component: {} })
    return { open, sub }
  }

  it('calls openTabAdjacent for the where option as a string or an object and falls back to openTab otherwise', async () => {
    const onError = vi.fn()
    const unregSpy = vi.fn()
    const openTabAdjacent = vi.fn(async (_kind: string, path?: string) => {
      if (path === 'Samples/FailAdj.md') throw new Error('adj fail')
      return 'tab-2'
    })
    const openTab = vi.fn(async (_kind: string, path?: string) => {
      if (path === 'Samples/FailOpen.md') throw new Error('open fail')
      return 'tab-1'
    })
    const deps = createDeps({ openTabAdjacent, openTab, onError })
    const { open, sub } = registerKind(deps, unregSpy)

    open('Samples/One.md', 'One', 'split')
    open('Samples/Two.md', 'Two', { where: 'split' })
    open('Samples/Three.md', 'Three', { where: 'current' })
    open('Samples/FailAdj.md', 'FailAdj', 'split')
    open('Samples/FailOpen.md', 'FailOpen')

    await new Promise((resolve) => setTimeout(resolve, 0))

    expect(openTabAdjacent.mock.calls).toStrictEqual([
      ['sample', 'Samples/One.md'],
      ['sample', 'Samples/Two.md'],
      ['sample', 'Samples/FailAdj.md'],
    ])
    expect(openTab.mock.calls).toStrictEqual([
      ['sample', 'Samples/Three.md'],
      ['sample', 'Samples/FailOpen.md'],
    ])
    expect(onError).toHaveBeenCalledTimes(2)

    sub.dispose()
    sub.dispose()
    expect(unregSpy).toHaveBeenCalledTimes(1)
  })

  it('reveals the line it is opened at in the editor of the new tab', async () => {
    const revealLine = vi.fn(async (_line: number) => undefined)
    const openTab = vi.fn(async () => 'tab-1')
    const deps = createDeps({ openTab, getTabState: () => ({ revealLine }) })
    const { open } = registerKind(deps)

    open('Samples/One.md', 'One', { where: 'current', line: 12 })
    open('Samples/Two.md', 'Two', { where: 'current' })
    await new Promise((resolve) => setTimeout(resolve, 0))

    expect(revealLine.mock.calls).toStrictEqual([[12]])
  })

  it('opens the tab in the current pane for any other option and tolerates non-function unreg', () => {
    const openTab = vi.fn(async (_kind: string, _at?: string) => 'tab-1')
    const { open, sub } = registerKind(createDeps({ openTab }), undefined)

    open('Samples/One.md')
    open('Samples/Two.md', 'Two', { where: 'current' })
    open('Samples/Three.md', 'Three', null)
    open('Samples/Four.md', 'Four', 'split')

    expect(openTab.mock.calls.map((call) => call[1])).toStrictEqual([
      'Samples/One.md',
      'Samples/Two.md',
      'Samples/Three.md',
      'Samples/Four.md',
    ])
    sub.dispose()
    sub.dispose()
  })
})

describe('the settings of a window that keeps none', () => {
  it('answers nothing and follows nothing', () => {
    const host = createTestPluginHost(createDeps())
    const ctx = host.lifecycle.createContext('sample.plugin')

    expect(ctx.plugin.settings.get('fontSize')).toBeUndefined()
    expect(() => ctx.plugin.settings.onChange('fontSize', vi.fn()).dispose()).not.toThrow()
  })
})

describe('a reader opened at a selector', () => {
  it('sets a new selector on the state of the opened tab and skips a tab without state or selector', async () => {
    const readers = new Map<string, (path: string, selector: unknown, ranges?: unknown) => void>()
    const states: Record<string, { selector?: unknown; ranges?: unknown }> = {
      'tab-1': { ranges: null },
    }
    const onError = vi.fn()
    const unregExt = vi.fn()
    const getTabState = vi.fn((id: string) => states[id])
    const openTab = vi.fn(async (_kind: string, path?: string) => {
      if (path === 'Books/Fail.bin') throw new Error('reader fail')
      return path === 'Books/Gone.bin' ? 'tab-2' : 'tab-1'
    })
    const icon = { name: 'Icon' }
    const registerExtensionReader = vi.fn((ext: string, reader: unknown, _icon?: unknown) => {
      readers.set(ext, reader as (path: string, selector: unknown) => void)
      return unregExt
    })
    const host = createTestPluginHost(
      createDeps({
        openTab,
        onError,
        getTabState,
        getReaderExtensions: () => ['bin'],
        registerExtensionReader,
      }),
    )
    const sub1 = host.lifecycle
      .createContext('sample.plugin', declaring('sample.plugin'))
      .plugin.register.addReader({ id: 'reader:bin', component: STUB_COMPONENT, icon })
    const sub2 = host.lifecycle
      .createContext('sample.plugin', declaring('sample.plugin'))
      .plugin.register.addReader({ id: 'unprefixed', component: STUB_COMPONENT })
    const selector = { page: 3 }

    readers.get('bin')?.('Books/Unprefixed.bin', undefined)
    await vi.waitFor(() => expect(openTab).toHaveBeenCalledTimes(1))
    expect(openTab.mock.calls[0]).toStrictEqual(['reader:unprefixed', 'Books/Unprefixed.bin'])
    expect(getTabState).not.toHaveBeenCalled()

    sub2.dispose()
    sub2.dispose()
    expect(unregExt).toHaveBeenCalledTimes(1)

    // Re-register reader:bin to test selector setting and error handling
    sub1.dispose()
    host.lifecycle
      .createContext('sample.plugin', declaring('sample.plugin'))
      .plugin.register.addReader({ id: 'reader:bin', component: STUB_COMPONENT, icon })
    readers.get('bin')?.('Books/One.bin', selector)
    readers.get('bin')?.('Books/Gone.bin', selector)
    readers.get('bin')?.('Books/Fail.bin', selector)
    await vi.waitFor(() => expect(openTab).toHaveBeenCalledTimes(4))
    await Promise.resolve()

    expect(openTab.mock.calls[1]).toStrictEqual(['reader:bin', 'Books/One.bin'])
    expect(states['tab-1']?.selector).toStrictEqual(selector)
    expect(states['tab-1']?.selector).not.toBe(selector)
    expect(states['tab-1']?.ranges).toBeNull()
    const ranges = [{ from: 1, to: 5 }]
    readers.get('bin')?.('Books/One.bin', selector, ranges)
    await new Promise((r) => setTimeout(r, 0))
    expect(states['tab-1']?.ranges).toStrictEqual(ranges)
    expect(states['tab-1']?.ranges).not.toBe(ranges)
    expect(registerExtensionReader.mock.calls[0]?.[2]).toBe(icon)
    expect(onError).toHaveBeenCalledWith('sample.plugin', expect.any(Error))
    sub1.dispose()

    // Reader without getTabState or getReaderExtensions
    let noStateReader: ((path: string, selector: unknown) => void) | undefined
    const hostNoState = createTestPluginHost(
      createDeps({
        openTab,
        getReaderExtensions: () => ['raw'],
        registerExtensionReader: (_ext, r) => {
          noStateReader = r as (path: string, selector: unknown) => void
          return vi.fn()
        },
      }),
    )
    hostNoState.lifecycle
      .createContext('p', declaring('p'))
      .plugin.register.addReader({ id: 'raw', component: STUB_COMPONENT })
    noStateReader?.('Books/Raw.raw', { page: 1 })
    await Promise.resolve()

    const hostNoExts = createTestPluginHost(createDeps())
    expect(() =>
      hostNoExts.lifecycle
        .createContext('p', declaring('p'))
        .plugin.register.addReader({ id: 'none', component: STUB_COMPONENT }),
    ).not.toThrow()
  })
})

describe('a registration that fails after its tab kind was registered', () => {
  it('leaves no tab kind of a tab kind whose editor registration throws', () => {
    const unregisterKind = vi.fn()
    const host = createTestPluginHost(
      createDeps({
        target: 'desktop.notes',
        registerKind: vi.fn(() => unregisterKind),
        registerEditor: () => {
          throw new Error('editor refused')
        },
      }),
    )
    const context = host.lifecycle.createContext('sample.plugin', declaring('sample.plugin'))

    expect(() =>
      context.plugin.register.addTabKind({ kind: 'sample', component: {} }),
    ).toThrowError('editor refused')
    expect(unregisterKind).toHaveBeenCalledTimes(1)
    expect(host.registered.getRegisteredTabKinds()).toHaveLength(0)
  })

  it('leaves no tab kind of a reader whose extension registration throws', () => {
    const order: string[] = []
    const unregisterKind = vi.fn(() => {
      order.push('kind')
    })
    const unregisterFirstExt = vi.fn(() => {
      order.push('ext1')
    })
    const host = createTestPluginHost(
      createDeps({
        target: 'desktop.notes',
        registerKind: vi.fn(() => unregisterKind),
        getReaderExtensions: () => ['ext1', 'bin'],
        registerExtensionReader: (ext) => {
          if (ext === 'ext1') return unregisterFirstExt
          throw new Error('extension refused')
        },
      }),
    )
    const context = host.lifecycle.createContext('sample.plugin', declaring('sample.plugin'))

    expect(() =>
      context.plugin.register.addReader({ id: 'raw', component: STUB_COMPONENT }),
    ).toThrowError('extension refused')
    expect(unregisterKind).toHaveBeenCalledTimes(1)
    expect(unregisterFirstExt).toHaveBeenCalledTimes(1)
    expect(order).toStrictEqual(['ext1', 'kind'])
    expect(host.registered.getRegisteredReaders()).toHaveLength(0)
  })

  it('distinguishes reader ids from tab kind ids', async () => {
    const host = createTestPluginHost(createDeps())
    host.contextHost.registration.registerTabKind('p1', { kind: 'pdf', component: {} })
    expect(() =>
      host.contextHost.registration.registerReader('p2', { id: 'pdf', component: STUB_COMPONENT }),
    ).not.toThrow()
    host.contextHost.registration.registerReader('p1', {
      id: 'custom',
      component: STUB_COMPONENT,
    })
    expect(() =>
      host.contextHost.registration.registerTabKind('p2', { kind: 'custom', component: {} }),
    ).not.toThrow()

    const startPlugin = vi.fn(async () => undefined)
    const manifests = [
      createMockManifest('other.p', { settingsViews: ['v'] }),
      createMockManifest('empty.p'),
      createMockManifest('decl.p', { settingsViews: ['floor'] }),
    ]
    const hostSettings = createTestPluginHost(
      createDeps({
        startPlugin,
        findPluginsOf: (match) => manifests.filter(match).map((m) => m.id),
      }),
    )
    expect(host.registered.getSettingsViews('decl.p').size).toBe(0)
    expect(hostSettings.registered.getSettingsViews('empty.p').size).toBe(0)
    await new Promise((r) => setTimeout(r, 0))
    expect(startPlugin).not.toHaveBeenCalled()

    expect(hostSettings.registered.getSettingsViews('decl.p').size).toBe(0)
    await new Promise((r) => setTimeout(r, 0))
    expect(startPlugin).toHaveBeenCalledExactlyOnceWith('decl.p')

    startPlugin.mockClear()
    hostSettings.contextHost.registration.registerSettingsView('decl.p', {
      id: 'floor',
      component: COMPONENT_A,
    })
    expect(hostSettings.registered.getSettingsViews('decl.p').size).toBe(1)
    await new Promise((r) => setTimeout(r, 0))
    expect(startPlugin).not.toHaveBeenCalled()

    expect(() =>
      hostSettings.lifecycle.registerManifest('bare.m', {
        ...createMockManifest('bare.m'),
        contributes: undefined,
      }),
    ).not.toThrow()

    expect(host.slots.getEntries('titleBar')).toStrictEqual([])
    const reportSlotIssue = vi.fn()
    const slotStartPlugin = vi.fn(async () => undefined)
    const hostSlots = createTestPluginHost(
      createDeps({
        startPlugin: slotStartPlugin,
        reportSlotIssue,
        getSlotWhenValues: () => ({ 'window.isVaultReady': true }),
        createSlotCommandFinder: () => (cmd) =>
          cmd === 'p1:run' ? { title: 'Run', isEnabled: true, hasItems: false } : undefined,
        getSlotEntries: () => [
          { pluginId: 'p1', slot: 'titleBar', command: 'run', when: 'window.isVaultReady' },
          { pluginId: 'p1', slot: 'titleBar', command: 'run', when: 'invalid.var' },
          { pluginId: 'p2', slot: 'titleBar', view: 'unregistered' },
        ],
      }),
    )
    const slotEntries = hostSlots.slots.getEntries('titleBar')
    expect(slotEntries).toHaveLength(1)
    expect(reportSlotIssue).toHaveBeenCalledWith(
      'p1',
      expect.stringContaining('invalid.var'),
      'error',
    )
    await new Promise((r) => setTimeout(r, 0))
    expect(slotStartPlugin).toHaveBeenCalledWith('p2')
  })
})

describe('the tab kind of a reader', () => {
  it('accepts the files of the extensions the window names for the reader', () => {
    const kinds: AnyTabKind[] = []
    const host = createTestPluginHost(
      createDeps({
        registerKind: (kind) => {
          kinds.push(kind)
          return () => undefined
        },
        getReaderExtensions: (pluginId, readerId) =>
          pluginId === 'sample.plugin' && readerId === 'pdf' ? ['.pdf'] : [],
      }),
    )

    host.lifecycle
      .createContext('sample.plugin', declaring('sample.plugin'))
      .plugin.register.addReader({ id: 'pdf', component: STUB_COMPONENT })
    const canShow = kinds.find((one) => one.kind === 'reader:pdf')?.address?.canShow

    expect(canShow?.('Library/Field Guide.pdf')).toBe(true)
    expect(canShow?.('Notes/Harbor.md')).toBe(false)
  })
})
