/**
 * The connection between the plugin host and the commands of the window: what a plugin reads of the
 * commands, and the commands a plugin runs.
 */
import type { Component } from 'vue'
import type { PluginHost } from '@numen/plugin-loader'
import type { Command } from '@/entities/command'
import type { CommandDeps, CommandTarget } from '@/shared/model/command'
import {
  createInvocationRunner,
  createVaultOpener,
  type createWindowPalette,
} from '@/features/command-palette'
import {
  createWindowCommands,
  getAppCommandIds,
  getListedCommandIds,
  type HostPort,
} from '@/features/plugin-host'
import type { createCommandSources } from './createCommandSources'

/** What the commands of the window a plugin reads and runs are made from. */
export interface HostCommandsDeps {
  readonly pluginHost: Pick<PluginHost, 'commands'>
  readonly appCommands: readonly Command[]
  readonly getTarget: () => CommandTarget
  readonly items: ReturnType<typeof createCommandSources>['items']
  readonly palette: Pick<ReturnType<typeof createWindowPalette>, 'runs'>
}

/** The commands of the window a plugin reads and runs: those of the app and those the plugins list. */
export function createHostCommands(deps: HostCommandsDeps) {
  const { items } = deps
  const appIds = getAppCommandIds(deps.appCommands)
  return createWindowCommands({
    getAppIds: () => appIds,
    getPluginIds: () => getListedCommandIds(deps.pluginHost),
    runCommandToEnd: deps.palette.runs.runCommandToEnd,
    listItems: items.listCommandItems,
    runWithItem: items.runWithItem,
    getTarget: deps.getTarget,
  })
}

/** What the port the plugin host reads is connected to. */
export interface HostConnectionDeps {
  readonly hostPort: HostPort
  readonly commands: ReturnType<typeof createWindowCommands>
  readonly getTarget: () => CommandTarget
  readonly palette: Pick<ReturnType<typeof createWindowPalette>, 'paletteSwitch'>
  readonly commandDeps: CommandDeps
  readonly getCommandIcon: (id: string) => Component | undefined
}

/** Connects the port the plugin host reads to the commands of the window. */
export function connectHostPort(deps: HostConnectionDeps): void {
  const { commandDeps, getTarget } = deps
  deps.hostPort.connect({
    commands: deps.commands,
    isPaletteOpen: deps.palette.paletteSwitch.isOpen,
    runInvocation: createInvocationRunner(() => commandDeps),
    openVault: createVaultOpener(commandDeps, getTarget),
    getCommandIcon: deps.getCommandIcon,
  })
}
