import { SETTINGS_IDENTITY_PAGE, SETTINGS_OPEN_COMMAND, type CommandsHost } from '@numen/plugin-sdk'
import { getCommandOwner } from '../../commandId'
import type { RequirePermission } from './permission'

/**
 * The commands of the application that plugins run without a slot listing them, because a plugin
 * starts them from its own button: the one place to widen when a plugin needs another.
 */
const RUNNABLE_APP_COMMANDS: ReadonlySet<string> = new Set([
  'app:vault.create',
  'app:settings.open',
  'app:file.reveal',
])

/** Any text is a value of the argument. */
const ANY_TEXT = 'text'

/**
 * The values each argument of app:settings.open takes, as libs/shared/protocol/commands.json
 * declares them: any text, or one of a list.
 */
const SETTINGS_OPEN_VALUES: ReadonlyMap<string, typeof ANY_TEXT | readonly string[]> = new Map<
  string,
  typeof ANY_TEXT | readonly string[]
>([
  ['plugin', ANY_TEXT],
  ['setting', ANY_TEXT],
  ['page', [SETTINGS_IDENTITY_PAGE]],
])

/** What decides whether a plugin runs a command it does not own. */
export interface CommandRunPolicy {
  readonly pluginId: string
  readonly isListed: (command: string) => boolean
  readonly getPermission?: (command: string) => string | undefined
  readonly checkPermission?: RequirePermission
}

/** The name of the first value of app:settings.open the command does not take, or nothing. */
function findRefusedValue(
  command: string,
  values: Readonly<Record<string, string>> | undefined,
): string | undefined {
  if (command !== SETTINGS_OPEN_COMMAND || values === undefined) return undefined
  return Object.entries(values).find(([name, value]) => {
    const taken = SETTINGS_OPEN_VALUES.get(name)
    return taken === undefined || (taken !== ANY_TEXT && !taken.includes(value))
  })?.[0]
}

/**
 * The commands service with a `run` that refuses a command the plugin does not own, no slot lists
 * and the short list of application commands lacks, and a value app:settings.open does not take.
 * The refusal rejects.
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
