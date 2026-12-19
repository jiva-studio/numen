import { COMMAND } from '@/shared/model/command'

/** The fix a health item offers: a command and the values of its arguments. */
interface PluginHealthAction {
  readonly command: string
  readonly values: Readonly<Record<string, string>>
  readonly title: string
}

/** What decides whether the window offers the fix of a health item. */
export interface HealthActionGate {
  readonly canRunCommand: (command: string) => boolean
  readonly isPluginEnabled: (pluginId: string) => boolean
}

/**
 * Whether the window offers the fix: a command it runs and, for the command that turns a plugin on,
 * a plugin that is off.
 */
export function isHealthActionOffered<Action extends PluginHealthAction>(
  action: Action | undefined,
  gate: HealthActionGate,
): action is Action {
  if (!action || !gate.canRunCommand(action.command)) return false
  return (
    action.command !== COMMAND.enablePlugin ||
    !gate.isPluginEnabled(action.values['plugin'] ?? '')
  )
}
