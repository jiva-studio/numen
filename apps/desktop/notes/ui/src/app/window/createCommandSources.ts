/**
 * The commands the palettes list: the commands of the application, the settings and the plugins,
 * and the items the commands of the plugins offer.
 */
import type { PluginHost } from '@numen/plugin-host'
import { createAppItemRunner } from '@/features/command-palette'
import {
  createCommandItems,
  createPaletteCommandList,
  type DeclaredCommands,
  type usePluginCommands,
} from '@/features/plugin-commands'
import type { Command } from '@/entities/command'
import { getBindingKeys, type CommandDeps, type CommandTarget } from '@/shared/model/command'
import { getUserAgent } from './getUserAgent'

/** What the commands the palettes list are taken from. */
export interface CommandSourcesDeps {
  readonly appCommands: readonly Command[]
  readonly settingPalette: { readonly getCommands: () => readonly Command[] }
  readonly commandDeclarations: DeclaredCommands
  readonly pluginHost: Pick<PluginHost, 'commands' | 'keybindings'>
  readonly plugin: Pick<
    ReturnType<typeof usePluginCommands>,
    'getPaletteEntries' | 'getShortcutEntries' | 'getCommandNote'
  >
  readonly getTarget: () => CommandTarget
  readonly commandDeps: CommandDeps
}

export function createCommandSources(deps: CommandSourcesDeps) {
  const getAppCommands = () =>
    deps.appCommands.map((row) => {
      const { keys: _keys, ...command } = row
      const key = deps.pluginHost.keybindings.getKeyFor(row.id)
      return { ...command, ...getBindingKeys(key, getUserAgent()) }
    })
  const paletteCommands = createPaletteCommandList({
    getAppCommands,
    getSettingCommands: deps.settingPalette.getCommands,
    declaredCommands: deps.commandDeclarations,
    getPluginEntries: deps.plugin.getPaletteEntries,
  })
  const items = createCommandItems({
    getAppCommands: paletteCommands.listAppCommands,
    pluginCommands: deps.pluginHost.commands,
    getTarget: deps.getTarget,
    runApp: createAppItemRunner(deps.commandDeps),
    getCommandNote: deps.plugin.getCommandNote,
  })
  const listShortcutCommands = () =>
    paletteCommands.listShortcutCommands(deps.plugin.getShortcutEntries())
  return { paletteCommands, items, listShortcutCommands }
}
