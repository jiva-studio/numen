import { COMMAND } from '@/shared/model/command'
import type { PluginHealthItem } from '../api/health'

/** The fix a health item offers. */
export type PluginHealthAction = NonNullable<PluginHealthItem['action']>

/** What decides whether the window offers the fix of a health item. */
export interface HealthActionGate {
  readonly canRunCommand: (command: string) => boolean
  readonly isPluginEnabled: (pluginId: string) => boolean
}

/**
 * Whether the window offers the fix: a command it runs and, for the command that turns a plugin on,
 * a plugin that is off.
 */
export function isHealthActionOffered(
  action: PluginHealthAction | undefined,
  gate: HealthActionGate,
): action is PluginHealthAction {
  if (!action || !gate.canRunCommand(action.command)) return false
  return (
    action.command !== COMMAND.enablePlugin ||
    !gate.isPluginEnabled(action.values['plugin'] ?? '')
  )
}
