import {
  SETTINGS_IDENTITY_PAGE,
  SETTINGS_OPEN_COMMAND,
  type CommandsHost,
} from '@numen/plugin-sdk'
import { getCommandOwner } from '../../commandId'
import type { RequirePermission } from './permission'

/** Any text is a value of the argument. */
const ANY_TEXT = 'text'

/** The values an argument takes: any text, or one of a list. */
type ArgumentValues = typeof ANY_TEXT | readonly string[]

/**
 * The commands of the application that plugins run without a slot listing them, because a plugin
 * starts them from its own button, with the values each of their arguments takes, as
 * libs/shared/protocol/commands.json declares them: the one place to widen when a plugin needs another.
 */
const RUNNABLE_APP_COMMANDS: ReadonlyMap<string, ReadonlyMap<string, ArgumentValues>> = new Map([
  ['app:vault.create', new Map<string, ArgumentValues>()],
  [
    SETTINGS_OPEN_COMMAND,
    new Map<string, ArgumentValues>([
      ['plugin', ANY_TEXT],
      ['setting', ANY_TEXT],
      ['page', [SETTINGS_IDENTITY_PAGE]],
    ]),
  ],
  ['app:file.reveal', new Map<string, ArgumentValues>([['kind', ANY_TEXT]])],
])

/** What decides whether a plugin runs a command it does not own. */
export interface CommandRunPolicy {
  readonly pluginId: string
  readonly isListed: (command: string) => boolean
  readonly getPermission?: (command: string) => string | undefined
  readonly checkPermission?: RequirePermission
}

/** The name of the first value an application command of the short list does not take, or nothing. */
function findRefusedValue(
  command: string,
  values: Readonly<Record<string, string>> | undefined,
): string | undefined {
  const accepted = RUNNABLE_APP_COMMANDS.get(command)
  if (accepted === undefined || values === undefined) return undefined
  return Object.entries(values).find(([name, value]) => {
    const taken = accepted.get(name)
    return taken === undefined || (taken !== ANY_TEXT && !taken.includes(value))
  })?.[0]
}

/**
 * The commands service with a `run` that refuses a command the plugin does not own, no slot lists
 * and the short list of application commands lacks, and a value an application command of that list
 * does not take. The refusal rejects.
 */
export function limitCommands(commands: CommandsHost, policy: CommandRunPolicy): CommandsHost {
  const canRun = (command: string): boolean =>
    getCommandOwner(command) === policy.pluginId ||
    RUNNABLE_APP_COMMANDS.has(command) ||
    policy.isListed(command)
  return {
    getIds: () => commands.getIds(),
    watch: (handler) => commands.watch(handler),
    listItems: (command, target) => commands.listItems(command, target),
    run: (...args) => {
      if (!canRun(args[0])) {
        return Promise.reject(
          new Error(
            `Plugin "${policy.pluginId}" runs the command "${args[0]}", which it does not own and no slot lists`,
          ),
        )
      }
      const refused = findRefusedValue(args[0], args[3])
      if (refused !== undefined) {
        return Promise.reject(
          new Error(
            `Plugin "${policy.pluginId}" runs the command "${args[0]}" with a value of "${refused}" that the command does not take`,
          ),
        )
      }
      const permission = policy.getPermission?.(args[0])
      if (permission) {
        try {
          policy.checkPermission?.(permission, 'commands.run')
        } catch (error) {
          return Promise.reject(error)
        }
      }
      return commands.run(...args)
    },
  }
}
