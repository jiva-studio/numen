/**
 * The keys of the plugins as the window handles them: a key event is matched against the keybindings
 * of the registry, and the command of the winner is run over the note in front.
 */
import { isSharedCommand, type CommandNote, type CommandTarget } from '@numen/plugin-sdk'
import { APP_COMMAND_OWNER, getCommandOwner } from '../commandId'
import type { Keybinding, KeybindingRegistry } from '../keybindings'
import { type WhenValues, getWhenValues } from '../when'
import type { AvailableCommand } from './available'
import { reportError } from './events'
import type { CommandRun, HostDeps } from './types'

/** Runs a command of the application a key is bound to, with the values of the keybinding. */
type RunAppKey = (command: string, values: Readonly<Record<string, string>>) => void

/** What a key is judged and run over: the target of the note in front, and the runner of the application keys. */
export interface KeyContext {
  readonly target?: CommandTarget | undefined
  readonly runApp?: RunAppKey | undefined
  /** The window also lists commands it runs through the core. */
  readonly canRunUser?: ((binding: Keybinding) => boolean) | undefined
}

export interface ShortcutParts {
  readonly deps: HostDeps
  readonly keybindings: KeybindingRegistry
  readonly getAvailableCommands: () => readonly AvailableCommand[]
  readonly executeCommand: (id: string, note: CommandNote, run?: CommandRun) => Promise<boolean>
}

function getContext(deps: HostDeps, target: CommandTarget | undefined): WhenValues {
  return (
    deps.slots.getSlotWhenValues(target) ??
    getWhenValues({
      window: deps.commands.getWindowValues(),
      target,
      contentTypes: deps.commands.getContentTypes(),
    })
  )
}

/**
 * Creates the handler of key events. It returns whether the event is a key it runs, which the caller
 * answers by preventing the default of the event; that is known before the command runs. A key whose
 * command belongs to the application is handed to `runApp`, or left to the window where none is given;
 * a command of a plugin that has not started starts it and runs once it has. With a target, the
 * condition of the command is judged over it as well as the key's own.
 */
export function createShortcutHandler(parts: ShortcutParts) {
  const { deps, keybindings } = parts
  return (
    event: KeyboardEvent,
    getNote: () => Promise<CommandNote>,
    keyContext: KeyContext = {},
  ): boolean => {
    const { target, runApp } = keyContext
    const context = getContext(deps, target)
    const available = new Map(parts.getAvailableCommands().map((one) => [one.id, one]))
    const canRun = (binding: Keybinding): boolean => {
      if (binding.isUser && keyContext.canRunUser) return keyContext.canRunUser(binding)
      if (getCommandOwner(binding.command) === APP_COMMAND_OWNER) return true
      if (isSharedCommand(binding.command)) {
        return (deps.commands.getHandlerDeclarations() ?? []).some(
          (one) => one.command === binding.command,
        )
      }
      const command = available.get(binding.command)
      if (!command) return false
      if (target === undefined) return true
      return (
        deps.commands.whenReader.getCondition(command.declaration.when)?.evaluate(context) ?? false
      )
    }
    const binding = keybindings.match(event, context, canRun)
    if (!binding) return false
    if (
      getCommandOwner(binding.command) === APP_COMMAND_OWNER ||
      (binding.isUser && keyContext.canRunUser && !available.has(binding.command))
    ) {
      if (!runApp) return false
      runApp(binding.command, binding.values)
      return true
    }
    const pluginId = available.get(binding.command)?.declaration.pluginId ?? binding.owner
    getNote()
      .then((note) => parts.executeCommand(binding.command, note, { values: binding.values }))
      .catch((error: unknown) => reportError(deps, pluginId, error))
    return true
  }
}
