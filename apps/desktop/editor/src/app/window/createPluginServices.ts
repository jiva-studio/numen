/**
 * The services a plugin is given by the window: the workspace, the notes and files of the vault,
 * and what the window owns: the buffers, the tasks, the commands, the vaults and the
 * window itself.
 */
import type { Ref } from 'vue'
import type { BackgroundTaskHost, CommandsHost, WindowControls } from '@numen/plugin-loader'
import type { NoticeQueue } from '@numen/workbench'
import type { CloudVault } from '@/entities/vault'
import { createWindowBackgroundTasks } from '@/features/background-tasks'
import { createBufferHost } from '@/features/file-conflict'
import {
  createVaultAccess,
  createWindowService,
  createWindowVaults,
  createWorkspaceService,
  type HostPort,
  type PluginNotes,
} from '@/features/plugin-host'
import type { CommandTarget } from '@/shared/model/command'
import type { MessageLog } from '@/shared/model/notices/messages'
import type { createVaultServices } from './createVaultServices'
import type { createTabsPart } from './createTabsPart'
import type { WindowApi } from './createWindowApi'

type VaultServices = ReturnType<typeof createVaultServices>

/** What the workspace a plugin is given is made from. */
export interface PluginWorkspaceDeps {
  readonly log: MessageLog
  readonly tabs: ReturnType<typeof createTabsPart>
  readonly window: VaultServices['window']
  readonly hostPort: Pick<HostPort, 'getCommandIcon'>
}

/** The workspace of the window: its tabs, files, icons and messages. */
export function createPluginWorkspace(deps: PluginWorkspaceDeps) {
  return createWorkspaceService({
    log: deps.log,
    windowTabs: deps.tabs.windowTabs,
    tabOpeners: deps.tabs.tabOpeners,
    tabSync: deps.tabs.tabSync,
    window: deps.window,
    getPluginCommandIcon: deps.hostPort.getCommandIcon,
  })
}

/** What the notes, the links and the files a plugin is given are made from. */
export interface PluginAccessDeps {
  readonly api: WindowApi['vault']
  readonly making: VaultServices['editing']['making']
  readonly pluginNotes: PluginNotes
  readonly getTarget: () => CommandTarget
  readonly hostPort: Pick<HostPort, 'runInvocation'>
  readonly plugins?: Readonly<Ref<readonly object[]>> | undefined
}

/** The notes, the links and the files a plugin is given. */
export function createPluginAccess(deps: PluginAccessDeps) {
  return createVaultAccess({
    notes: deps.api.note,
    files: deps.api.file,
    downloads: deps.api.downloads,
    relations: deps.api.relations,
    search: deps.api.search,
    making: deps.making,
    pluginNotes: deps.pluginNotes,
    plugins: deps.plugins,
    invoking: { getTarget: deps.getTarget, runCommand: deps.hostPort.runInvocation },
  })
}

/** What the background tasks of the plugins read of the window. */
export interface PluginBackgroundTasksDeps {
  readonly cancelTask: WindowApi['window']['tasks']['cancelTask']
  readonly log: MessageLog
  readonly notices: NoticeQueue
  readonly window: Pick<VaultServices['window'], 'health' | 'vault' | 'tasks' | 'pluginHealth'>
  readonly appearance: { readonly state: { readonly lost: Readonly<Ref<string>> } }
  readonly commands: Pick<CommandsHost, 'getIds' | 'run'>
  readonly getCommandTitle: (command: string) => string
  readonly getPluginName: (pluginId: string) => string
}

/** The tasks of the window and the health of the plugins, as the background tasks a plugin lists. */
export function createPluginBackgroundTasks(deps: PluginBackgroundTasksDeps): BackgroundTaskHost {
  const { window } = deps
  return createWindowBackgroundTasks({
    cancelTask: deps.cancelTask,
    log: deps.log,
    plugins: deps.notices,
    window: {
      lost: window.health.lost,
      unwatched: window.vault.unwatched,
      error: window.vault.error,
      tasks: window.tasks,
    },
    settings: { appearance: deps.appearance },
    health: {
      items: window.pluginHealth,
      commands: deps.commands,
      getCommandTitle: deps.getCommandTitle,
      getPluginName: deps.getPluginName,
    },
    writeMessage: deps.log.getWriter('command'),
  })
}

/** What the services a plugin is given that the window owns are made from. */
export interface WindowOwnedServicesDeps {
  readonly editing: Pick<VaultServices['editing'], 'fileFlush' | 'notes'>
  readonly window: Pick<VaultServices['window'], 'tasks'>
  readonly vaults: Pick<VaultServices['vaults'], 'vaultList'>
  readonly cloud?: Readonly<Ref<readonly CloudVault[]>> | undefined
  readonly hostPort: Pick<HostPort, 'commands' | 'openVault'>
  readonly backgroundTasks: BackgroundTaskHost
  readonly frame: WindowControls
  readonly log: MessageLog
}

/** The buffers, the tasks, the commands, the vaults and the window a plugin is given. */
export function createWindowOwnedServices(deps: WindowOwnedServicesDeps) {
  const { editing, window, vaults, hostPort, cloud } = deps
  return {
    buffers: createBufferHost({ fileFlush: editing.fileFlush }),
    noteBuffer: editing.notes,
    taskList: window.tasks,
    backgroundTasks: deps.backgroundTasks,
    commands: hostPort.commands,
    vaults: createWindowVaults({
      vaultList: vaults.vaultList,
      cloud,
      openVault: hostPort.openVault,
    }),
    window: createWindowService({ frame: deps.frame, writeMessage: deps.log.getWriter('command') }),
  }
}
