/** Each part of the window as its own factory wires it, over the parts it is made from. */
import { defineComponent, ref, shallowRef } from 'vue'
import { describe, expect, it, vi } from 'vitest'
import { SLOT, type SlotCommand } from '@numen/plugin-host'
import { createNoticeQueue } from '@numen/workbench'
import { ReportedError } from '@numen/result'
import type { Task } from '@/entities/window'
import { createTabNavigation } from '@/entities/tab'
import { createInvocation } from '@/features/command-palette'
import {
  createNoticeParts,
  createPluginNotes,
  createVaultFlags,
  createWindowFacts,
  createWindowService,
} from '@/features/plugin-host'
import { COMMAND } from '@/shared/model/command'
import { createTestTransports } from '@/testing/coreAnswers'
import { createNameAnswer, createWindowTransport, settle, vaultState } from '@/testing/window'
import { createTestWindowBase } from '@/testing/windowBase'
import { createPluginDeclarations } from './createPluginDeclarations'
import { createServiceParts } from './createPluginHost'
import {
  createPluginAccess,
  createPluginBackgroundTasks,
  createPluginWorkspace,
  createWindowOwnedServices,
} from './createPluginServices'
import { createVaultServices } from './createVaultServices'
import { createWindowApi } from './createWindowApi'
import { createWindowPalettes } from './createWindowPalettes'
import { createWindowPlugins } from './createWindowPlugins'
import { createWindowStart, registerWindowControls } from './createWindowStart'
import { createWindowTabMenu } from './createWindowTabMenu'
import { registerSettingsPage } from './registerSettingsPage'

type WindowApi = ReturnType<typeof createWindowApi>
type WindowBase = ReturnType<typeof createTestWindowBase>
type WindowPlugins = ReturnType<typeof createWindowPlugins>

const createApi = (): WindowApi =>
  createWindowApi(
    createTestTransports(
      createWindowTransport({ connectionCalls: { listRows: () => ({ rows: [] }) } }),
    ),
  )

const createPlugins = (base: WindowBase): WindowPlugins =>
  createWindowPlugins({
    foundation: base.foundation,
    tabs: base.tabs,
    vault: base.vault,
    windowSettings: base.windowSettings,
    getTarget: base.getTarget,
    appCommands: base.appCommands,
    picker: base.picker,
    itemLists: base.itemLists,
  })

const createPalettes = (base: WindowBase, plugins: WindowPlugins) =>
  createWindowPalettes({
    foundation: base.foundation,
    tabs: base.tabs,
    vault: base.vault,
    windowSettings: base.windowSettings,
    getTarget: base.getTarget,
    appCommands: base.appCommands,
    plugins,
    itemLists: base.itemLists,
  })

const expectMessage = (base: WindowBase, message: object) =>
  expect(base.foundation.log.messages.value).toEqual(
    expect.arrayContaining([expect.objectContaining(message)]),
  )

const openUnregisteredTab = (base: WindowBase) => {
  base.tabs.windowTabs.restored.openSavedTab({
    id: 'unavail-1',
    kind: 'unregistered.kind',
    path: 'notes/a.md',
  })
  return base.tabs.windowTabs.tabs.getTab('unavail-1')
}

const createSlotCommand = (command: string, title: string): SlotCommand => ({
  kind: 'command',
  key: `app/command/${command}`,
  pluginId: 'app',
  command,
  title,
  shortcut: '',
  hasItems: false,
})

const PLUGIN = {
  id: 'p1',
  name: 'Plugin One',
  version: '1.0.0',
  description: '',
  isActive: true,
  capabilities: [],
  hasFrontend: true,
  hasBackend: true,
  settings: [],
}

const DECLARED = {
  commands: [{ pluginId: 'p1', id: 'cmd1', title: 'Cmd 1', arguments: [] }],
  slots: [],
  handlers: [{ pluginId: 'p1', command: 'cards:review', title: 'Review cards', hasItems: false }],
  keybindings: [{ pluginId: 'p1', command: 'p1:cmd1', key: 'Mod+Shift+K' }],
}

const withDeclaredCommands = (
  api: WindowApi,
  calls: Partial<WindowApi['plugins']['declaredCommands']>,
): WindowApi => ({
  ...api,
  plugins: {
    ...api.plugins,
    declaredCommands: { ...api.plugins.declaredCommands, ...calls },
  },
})

describe('the calls of the window to the core', () => {
  it('answer the texts and the connections of a plugin', async () => {
    const api = createApi()

    expect(api.plugins.pluginHost.getPluginTexts('p1')).toBeDefined()
    expect(
      await api.plugins.pluginHost
        .getPluginConnections('p1', () => ({ dispose: () => undefined }))
        .listRows?.('llm.complete'),
    ).toStrictEqual([])
  })
})

describe('the foundation of the window', () => {
  it('writes a message for a setting that is not saved', async () => {
    const api = createApi()
    const base = createTestWindowBase({
      ...api,
      configuration: {
        ...api.configuration,
        settings: {
          ...api.configuration.settings,
          updateSettings: () => Promise.reject(new ReportedError('cfg-failed')),
        },
      },
    })

    await base.foundation.rest.write.writeSetting(['app', 'mode'], 'dark').catch(() => undefined)

    expectMessage(base, { name: 'configured', severity: 'error' })
  })

  it('writes a message for the connections that are not listed', async () => {
    const api = createApi()
    const base = createTestWindowBase({
      ...api,
      configuration: {
        ...api.configuration,
        connection: {
          ...api.configuration.connection,
          listConnections: () => Promise.reject(new ReportedError('conn-failed')),
        },
      },
    })

    await base.foundation.connections.load()

    expectMessage(base, { name: 'connections', severity: 'error' })
  })
})

describe('the base of the window', () => {
  it('requests the settings of the plugin a placeholder tab opens', () => {
    const base = createTestWindowBase(createApi())
    const onSettingsRequest = vi.fn()
    base.foundation.settingsRequests.subscribe(onSettingsRequest)
    const state = openUnregisteredTab(base)?.state as {
      services: { openPlugin: (id?: string) => void }
    }

    state.services.openPlugin('md.example.plugin')

    expect(onSettingsRequest).toHaveBeenCalledWith({ pluginId: 'md.example.plugin' })
  })

  it('opens a placed tab with the vault, and measures it once the scales change', async () => {
    const base = createTestWindowBase(createApi())
    const measure = vi.fn()
    base.tabs.windowTabs.kinds.registerKind({
      kind: 'measurable',
      open: () => ({ measure }),
      pane: defineComponent({ template: '<div />' }),
      getTitle: () => 'Measurable',
      display: { placement: { pane: 'main', order: 1 } },
    })

    base.tabParts.openCurrentVault()
    expect(base.tabs.windowTabs.tabs.tabs.value.some((t) => t.title === 'Measurable')).toBe(true)

    base.windowSettings.appearance.state.settings.value = { interfaceScale: 1.2, textScale: 1.1 }
    await settle()
    expect(measure).toHaveBeenCalled()
  })

  it('watches the tab links under the id of the window', async () => {
    const api = createApi()
    const watchTabLinks = vi.fn(async function* () {
      yield* []
    })
    const base = createTestWindowBase({
      ...api,
      tabs: { ...api.tabs, tabLinks: { ...api.tabs.tabLinks, watchTabLinks } },
    })

    const watched = base.tabs.linkSession.start()

    await vi.waitFor(() =>
      expect(watchTabLinks).toHaveBeenCalledWith(
        base.tabParts.moves.windowId,
        expect.any(AbortSignal),
      ),
    )
    base.tabs.linkSession.close()
    await watched
  })

  it('writes a message for a path the linked tabs did not receive', async () => {
    const api = createApi()
    const syncTabPath = () => Promise.reject(new ReportedError('sync-failed'))
    const base = createTestWindowBase({
      ...api,
      tabs: { ...api.tabs, tabLinks: { ...api.tabs.tabLinks, syncTabPath } },
    })
    base.tabs.windowTabs.kinds.registerKind({
      kind: 'outline',
      open: () => ({}),
      pane: defineComponent({ template: '<div />' }),
      address: { canShow: () => true },
    })
    base.tabs.tabLinks.applySnapshot({
      groups: [{ id: 'g1', tabs: ['t1', 't2'], path: 'notes/a.md', title: 'A', colorIndex: 0 }],
      tabs: [{ id: 't2', kind: 'outline', title: 'A', windowId: 'other' }],
      windows: [],
    })

    base.tabs.tabSync.syncPathFromTab('t1', 'notes/b.md', 'B')
    await settle()

    expectMessage(base, { name: 'command', severity: 'error', text: 'sync-failed' })
  })
})

describe('the vault services of the window', () => {
  it('hold the notes that are open, and write messages as commands', async () => {
    const api = createApi()
    const base = createTestWindowBase(api)
    const getWriter = vi.spyOn(base.foundation.log, 'getWriter')

    const vault = createVaultServices({
      api,
      settings: base.foundation.rest,
      log: base.foundation.log,
      windowTabs: base.tabs.windowTabs,
      tabOpeners: base.tabs.tabOpeners,
      navigation: createTabNavigation(base.tabs),
    })
    vault.editing.notes.open('note-tab-1', 'notes/Entropy.md')

    expect(getWriter).toHaveBeenCalledWith('command')
    expect(vault.editing.reached.getPath('note-tab-1')).toBe('notes/Entropy.md')
    expect(await base.itemLists.readFileKinds(['notes/Entropy.md'])).toBeInstanceOf(Map)
  })
})

describe('the declarations of the plugins', () => {
  const createDeclarations = (base: WindowBase, openFile = vi.fn(async () => undefined)) => {
    base.foundation.rest.state.plugins.value = [PLUGIN]
    const vaultFlags = createVaultFlags()
    const declarations = createPluginDeclarations({
      api: {
        ...base.foundation.api.plugins.declaredCommands,
        listDeclaredCommands: async () => DECLARED,
        runDeclaredHandler: async () => ({
          ok: true as const,
          value: { message: 'handler-ok', openedPath: 'notes/opened.md' },
          params: {},
        }),
      },
      rest: base.foundation.rest,
      log: base.foundation.log,
      vaultFlags,
      facts: createWindowFacts({
        appCommands: base.appCommands,
        getTarget: base.getTarget,
        isPaletteOpen: () => false,
        getVaultFlags: vaultFlags.getFlags,
      }),
      itemLists: {
        ...base.itemLists,
        readFileKinds: () => Promise.reject(new ReportedError('note-kind-failed')),
      },
      tabOpeners: { openFile },
    })
    return { ...declarations, openFile }
  }

  it('evaluate a condition over the settings of the application', () => {
    const base = createTestWindowBase(createApi())
    const { declared } = createDeclarations(base)

    base.foundation.rest.state.app.value = [
      {
        key: 'appearance.mode',
        type: 'enum',
        title: 'Mode',
        description: '',
        default: 'dark',
        value: 'dark',
      },
    ]

    expect(declared.whenContext.getConfig()).toStrictEqual({
      app: { appearance: { mode: 'dark' } },
    })
  })

  it('write a message for a note whose kind is not read', async () => {
    const base = createTestWindowBase(createApi())
    const { declared } = createDeclarations(base)

    declared.whenContext.getNote?.({ ...base.getTarget(), path: 'notes/a.md' })
    await settle()

    expectMessage(base, { name: 'command', severity: 'error', text: 'note-kind-failed' })
  })

  it('give the host the handlers and the commands the plugins declare', async () => {
    const { declared, hostParts } = createDeclarations(createTestWindowBase(createApi()))

    await declared.load()

    expect(hostParts[2]?.commands?.getHandlerDeclarations?.()).toStrictEqual([
      {
        pluginId: 'p1',
        command: 'cards:review',
        title: 'Review cards',
        hasItems: false,
        pluginName: 'Plugin One',
      },
    ])
    expect(hostParts[3]?.commands?.getCommandDeclarations?.()).toStrictEqual([
      { pluginId: 'p1', id: 'cmd1', title: 'Cmd 1' },
    ])
  })

  it('open the file a handler of a backend answers, and write its message', async () => {
    const base = createTestWindowBase(createApi())
    const { declared, hostParts, openFile } = createDeclarations(base)
    await declared.load()

    await hostParts[2]?.commands?.runBackendHandler?.({
      pluginId: 'p1',
      command: 'cards:review',
      target: { path: 'notes/a.md', title: 'A', isFolder: false, others: [], tab: '' },
    })

    expect(openFile).toHaveBeenCalledWith('notes/opened.md', '', 'current')
    expectMessage(base, { name: 'command', severity: 'info', text: 'handler-ok' })
  })
})

describe('the plugins of the window', () => {
  it('reach the buffers and the notes of the vault', async () => {
    const { vault } = createPlugins(createTestWindowBase(createApi())).pluginHost.contextHost

    const handler = vault.getBuffers()?.addFlushHandler(async () => undefined)
    expect(handler?.dispose).toBeTypeOf('function')
    handler?.dispose()
    await vault.getNotes()?.read('notes/Entropy.md')
  })

  it('are given the keys their commands declare', async () => {
    const api = withDeclaredCommands(createApi(), { listDeclaredCommands: async () => DECLARED })
    const plugins = createPlugins(createTestWindowBase(api))

    await plugins.declaredCommands.load()
    await settle()

    expect(plugins.pluginHost.keybindings.getKeyFor('p1:cmd1')).toBe('Mod+Shift+K')
  })
})

describe('the services a plugin is given', () => {
  const createWorkspace = (base: WindowBase, plugins: WindowPlugins) =>
    createPluginWorkspace({
      log: base.foundation.log,
      tabs: base.tabs,
      window: base.vault.window,
      hostPort: plugins.hostPort,
    })

  const createBackgroundTasks = (
    base: WindowBase,
    plugins: WindowPlugins,
    tasks: readonly Task[] = [],
  ) =>
    createPluginBackgroundTasks({
      cancelTask: () => Promise.reject(new ReportedError('cancel-failed')),
      log: base.foundation.log,
      notices: createNoticeQueue(),
      window: { ...base.vault.window, tasks: shallowRef(tasks) },
      appearance: base.windowSettings.appearance,
      health: {
        commands: plugins.hostPort.commands,
        getCommandTitle: (id) => id,
        getPluginName: (id) => id,
        isPluginEnabled: () => true,
      },
    })

  it('answer the day as a date', () => {
    const base = createTestWindowBase(createApi())

    const workspace = createWorkspace(base, createPlugins(base))

    expect(workspace.window.getToday()).toMatch(/^\d{4}-\d{2}-\d{2}$/)
  })

  it('write a message for a background task that is not cancelled', async () => {
    const base = createTestWindowBase(createApi())
    const plugins = createPlugins(base)
    const getWriter = vi.spyOn(base.foundation.log, 'getWriter')
    const backgroundTasks = createBackgroundTasks(base, plugins, [
      {
        id: 'task-1',
        label: 'Task 1',
        about: '',
        progress: { completedCount: 0, total: 0, counting: 'items' },
        error: '',
        source: { isUserStarted: false, pluginId: '', pluginName: '' },
        params: {},
        isCancellable: true,
        kind: 'work',
      },
    ])
    expect(getWriter).toHaveBeenCalledWith('command')

    await expect(backgroundTasks.cancel('task-1')).rejects.toThrow('cancel-failed')
    await settle()

    expectMessage(base, {
      name: 'command',
      severity: 'error',
      text: 'The task was not cancelled: cancel-failed',
    })
  })

  it('write a message for a window that is not minimized', async () => {
    const base = createTestWindowBase(createApi())
    const windowService = createWindowService({
      frame: {
        ...base.foundation.frame,
        minimizeWindow: () => Promise.reject(new ReportedError('minimize-failed')),
      },
      writeMessage: base.foundation.log.getWriter('command'),
    })

    windowService.minimize()
    await settle()

    expectMessage(base, { name: 'command', severity: 'error', text: 'minimize-failed' })
  })

  it('clear the notices of the plugin that asks', () => {
    const api = createApi()
    const base = createTestWindowBase(api)
    const plugins = createPlugins(base)
    const notices = createNoticeQueue()
    const clear = vi.spyOn(notices, 'clear')
    const pluginNotes = createPluginNotes({
      read: api.vault.note.readNote,
      write: api.vault.note.writeNote,
    })
    const serviceParts = createServiceParts({
      api,
      rest: base.foundation.rest,
      services: {
        workspace: createWorkspace(base, plugins),
        ...createPluginAccess({
          api: api.vault,
          making: base.vault.editing.making,
          pluginNotes,
          getTarget: base.getTarget,
          hostPort: plugins.hostPort,
        }),
        ...createWindowOwnedServices({
          editing: base.vault.editing,
          window: base.vault.window,
          vaults: base.vault.vaults,
          hostPort: plugins.hostPort,
          backgroundTasks: createBackgroundTasks(base, plugins),
        }),
        window: createWindowService({
          frame: base.foundation.frame,
          writeMessage: base.foundation.log.getWriter('command'),
        }),
      },
      noticeParts: createNoticeParts({ queue: notices }),
      pluginNotes,
      hostParts: [],
    })

    serviceParts[2]?.window?.clearNotices?.('p1')

    expect(clear).toHaveBeenCalledWith('p1')
  })
})

describe('the palettes of the window', () => {
  it('write a message for a version that is not deleted', async () => {
    const api = withDeclaredCommands(createApi(), {
      runDeclaredHandler: async () => ({
        ok: false as const,
        error: 'delete-version-failed',
        params: {},
      }),
    })
    const base = createTestWindowBase(api)
    const plugins = createPlugins(base)
    const getWriter = vi.spyOn(base.foundation.log, 'getWriter')
    const palettes = createPalettes(base, plugins)
    expect(getWriter).toHaveBeenCalledWith('command')

    await base.foundation.registry.get(COMMAND.deleteText)?.(
      {
        ...createInvocation(COMMAND.deleteText, { ...base.getTarget(), path: 'notes/a.md' }),
        name: 'v1',
      },
      palettes.commandDeps,
    )

    expectMessage(base, { name: 'command', severity: 'error', text: 'delete-version-failed' })
  })

  it('open the settings of a plugin and the search for a command', () => {
    const base = createTestWindowBase(createApi())
    const onSettingsRequest = vi.fn()
    base.foundation.settingsRequests.subscribe(onSettingsRequest)
    const palettes = createPalettes(base, createPlugins(base))

    palettes.commandDeps.navigator.openSettings({ pluginId: 'p1' })
    expect(onSettingsRequest).toHaveBeenCalledWith({ pluginId: 'p1' })

    palettes.commandDeps.navigator.search()
    expect(palettes.palette.search.open.value).toBe(true)
  })

  it('offer the commands of the menu of a search result on what is found', async () => {
    const base = createTestWindowBase(createApi())
    const plugins = createPlugins(base)
    const palettes = createPalettes(base, plugins)
    const { search } = palettes.palette
    vi.spyOn(plugins.pluginHost.slots, 'getEntries').mockImplementation((slot) =>
      slot === SLOT.paletteSearchResult ? [createSlotCommand(COMMAND.renameNote, 'Rename')] : [],
    )
    vaultState.names = [createNameAnswer('notes/Entropy.md', 'Entropy')]
    palettes.commandDeps.navigator.search()

    await search.setTyped('Entropy')

    await vi.waitFor(() =>
      expect(search.groups.value[0]?.items[0]?.actions?.length ?? 0).toBeGreaterThan(1),
    )
  })
})

describe('the start of the window', () => {
  it('draws the views of the plugin host of the window', () => {
    const base = createTestWindowBase(createApi())
    const plugins = createPlugins(base)
    const palettes = createPalettes(base, plugins)
    registerWindowControls({
      foundation: base.foundation,
      windowTabs: base.tabs.windowTabs,
      windowSettings: base.windowSettings,
      pluginHealth: base.vault.window.pluginHealth,
      getTarget: base.getTarget,
      plugins,
      palettes,
    })
    const getWriter = vi.spyOn(base.foundation.log, 'getWriter')

    const started = createWindowStart({
      foundation: base.foundation,
      tabs: base.tabs,
      tabParts: base.tabParts,
      vault: base.vault,
      itemLists: base.itemLists,
      windowSettings: base.windowSettings,
      plugins,
      palettes,
    })

    expect(getWriter).toHaveBeenCalledWith('command')
    expect(started.views.pluginHost).toBe(plugins.pluginHost)
  })
})

describe('the menu of a tab', () => {
  it('writes a message for a command that fails', async () => {
    const base = createTestWindowBase(createApi())
    openUnregisteredTab(base)
    const plugins = createPlugins(base)
    const writeMessage = vi.fn()
    const tabMenu = createWindowTabMenu({
      windowTabs: base.tabs.windowTabs,
      tabLinks: base.tabs.tabLinks,
      moves: base.tabParts.moves,
      pluginHost: {
        slots: {
          ...plugins.pluginHost.slots,
          getEntries: () => [createSlotCommand(COMMAND.closeTab, 'Close')],
        },
      },
      windowCommands: {
        ...createPalettes(base, plugins).windowCommands,
        run: () => Promise.reject(new ReportedError('tab-menu-failed')),
      },
      itemLists: base.itemLists,
      writeMessage,
    })

    tabMenu.open('unavail-1', { x: 10, y: 20 })
    tabMenu.choose('unavail-1', tabMenu.menu.value?.items[0]?.id ?? '')
    await settle()

    expect(writeMessage).toHaveBeenCalledWith('tab-menu-failed', 'error')
  })
})

describe('the settings page of the window', () => {
  it('is opened as a tab that knows the platform of the window', async () => {
    const base = createTestWindowBase(createApi())
    const plugins = createPlugins(base)
    const { windowTabs } = createTestWindowBase(createApi()).tabs
    registerSettingsPage({
      foundation: {
        ...base.foundation,
        frame: { ...base.foundation.frame, platform: ref('darwin' as const) },
      },
      windowSettings: base.windowSettings,
      windowTabs,
      plugins: {
        host: plugins.pluginHost,
        health: base.vault.window.pluginHealth,
        commands: plugins.hostPort.commands,
      },
    })

    const id = await windowTabs.tabs.openTabOfKind('settings', '')

    const state = windowTabs.tabs.getTab(id)?.state as {
      installation: { settings: { getPlatform: () => string } }
    }
    expect(state.installation.settings.getPlatform()).toBe('darwin')
  })
})
