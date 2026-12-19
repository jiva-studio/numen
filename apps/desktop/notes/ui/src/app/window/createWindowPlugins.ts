/**
 * The plugins of the window: the host and the loader, the commands the plugins declare and the
 * services a plugin is given, made without the host: the services reach the commands through the
 * port, which the palettes connect once they are made.
 */
import { APP_COMMAND_OWNER } from '@numen/plugin-host'
import { createCommandTitleReader } from '@/entities/command'
import type { PickerSession } from '@/features/command-palette'
import { useDeclaredCommands, type CommandItemLists } from '@/features/plugin-commands'
import {
  createHostPort,
  createNoticeParts,
  createPluginNotes,
  createSlotGroups,
  createVaultFlags,
  createWindowFacts,
  createWindowService,
  isCommandListed,
  syncFileProvider,
} from '@/features/plugin-host'
import { syncKeybindings } from '@/features/hotkeys'
import type { createWindowBase } from './createWindowBase'
import type { WindowFoundation } from './createWindowFoundation'
import { createPluginDeclarations } from './createPluginDeclarations'
import {
  createPluginHostSupport,
  createPluginSurfaces,
  createServiceParts,
} from './createPluginHost'
import {
  createPluginAccess,
  createPluginBackgroundTasks,
  createPluginWorkspace,
  createWindowOwnedServices,
} from './createPluginServices'

type WindowBase = ReturnType<typeof createWindowBase>

/** What the plugins of the window read of the foundation. */
type PluginsFoundation = Pick<
  WindowFoundation,
  'api' | 'log' | 'rest' | 'frame' | 'status' | 'registry'
>

/** What the plugins of the window read of the base. */
export interface WindowPluginsDeps {
  readonly foundation: PluginsFoundation
  readonly tabs: WindowBase['tabs']
  readonly vault: WindowBase['vault']
  readonly itemLists: CommandItemLists
  readonly windowSettings: WindowBase['windowSettings']
  readonly getTarget: WindowBase['getTarget']
  readonly appCommands: WindowBase['appCommands']
  readonly picker: PickerSession
}

interface BackgroundTaskHost {
  readonly window: WindowBase['vault']['window']
  readonly hostPort: ReturnType<typeof createHostPort>
  readonly notices: ReturnType<typeof createPluginSurfaces>['notices']
  readonly catalog: ReturnType<typeof createPluginDeclarations>['catalog']
}

function createBackgroundTasks(
  deps: Pick<WindowPluginsDeps, 'foundation' | 'windowSettings' | 'appCommands'>,
  host: BackgroundTaskHost,
) {
  return createPluginBackgroundTasks({
    cancelTask: deps.foundation.api.window.tasks.cancelTask,
    log: deps.foundation.log,
    notices: host.notices,
    window: host.window,
    appearance: deps.windowSettings.appearance,
    health: {
      commands: host.hostPort.commands,
      getCommandTitle: createCommandTitleReader(deps.appCommands),
      getPluginName: host.catalog.getName,
      isPluginEnabled: deps.foundation.status.state.isEnabled,
    },
  })
}

interface DeclaredCommandsHost {
  readonly foundation: PluginsFoundation
  readonly itemLists: CommandItemLists
  readonly pluginHost: ReturnType<typeof createPluginHostSupport>['pluginHost']
  readonly declarations: ReturnType<typeof createPluginDeclarations>
}

function startDeclaredCommands({
  foundation,
  itemLists,
  pluginHost,
  declarations,
}: DeclaredCommandsHost) {
  const { api, rest, registry } = foundation
  const declaredCommands = useDeclaredCommands({
    list: api.plugins.declaredCommands.listDeclaredCommands,
    run: api.plugins.declaredCommands.runDeclaredCommand,
    state: declarations.declared,
    registry,
    isListed: (id) => isCommandListed(pluginHost, id),
    hasBackend: declarations.catalog.hasBackend,
    listItems: itemLists.listItems,
  })
  syncKeybindings(
    pluginHost.keybindings,
    declaredCommands.contributions.keybindings,
    rest.state.plugins,
  )
  return { declaredCommands, slotGroups: createSlotGroups(declaredCommands) }
}

export function createWindowPlugins(deps: WindowPluginsDeps) {
  const { foundation, tabs, vault, itemLists, getTarget, appCommands } = deps
  const { api, log, rest, frame, status } = foundation
  const { note } = api.vault
  const { editing, window, vaults } = vault
  const hostPort = createHostPort()
  const { notices, picker, dialogs } = createPluginSurfaces(api.window.saveText, deps.picker)
  const pluginNotes = createPluginNotes({ read: note.readNote, write: note.writeNote })
  const vaultFlags = createVaultFlags()
  const declarations = createPluginDeclarations({
    api: api.plugins.declaredCommands,
    rest,
    log,
    vaultFlags,
    facts: createWindowFacts({
      appCommands,
      getTarget,
      isPaletteOpen: hostPort.isPaletteOpen,
      getVaultFlags: vaultFlags.getFlags,
    }),
    itemLists,
    tabOpeners: tabs.tabOpeners,
  })
  const services = {
    workspace: createPluginWorkspace({ log, tabs, window, hostPort }),
    ...createPluginAccess({
      api: api.vault,
      making: editing.making,
      pluginNotes,
      getTarget,
      hostPort,
    }),
    ...createWindowOwnedServices({
      editing,
      window,
      vaults,
      cloud: vaults.cloud.fresh,
      refreshCloud: vaults.cloud.refresh,
      hostPort,
      backgroundTasks: createBackgroundTasks(deps, {
        window,
        hostPort,
        notices,
        catalog: declarations.catalog,
      }),
    }),
    window: createWindowService({ frame, writeMessage: log.getWriter('command') }),
  }
  const { pluginHost, pluginLoader } = createPluginHostSupport({
    rest,
    catalog: declarations.catalog,
    status,
    frame,
    tabs,
    reports: declarations.reports,
    parts: createServiceParts({
      api,
      rest,
      services,
      noticeParts: createNoticeParts({ queue: notices, picker, dialogs: dialogs.host }),
      pluginNotes,
      hostParts: declarations.hostParts,
    }),
  })
  syncFileProvider(services.files, pluginHost.contextHost.events.onVaultChange, rest.state.plugins)
  vault.vaultChanges.subscribe((event) => {
    services.notes.clearRelatedNotes()
    pluginHost.contextHost.events.emitVaultChange(APP_COMMAND_OWNER, event)
  })
  const { declaredCommands, slotGroups } = startDeclaredCommands({
    foundation,
    itemLists,
    pluginHost,
    declarations,
  })
  return { hostPort, pluginHost, pluginLoader, declaredCommands, slotGroups, picker, dialogs }
}
