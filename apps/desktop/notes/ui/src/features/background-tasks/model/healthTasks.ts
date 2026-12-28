/**
 * The health items at error severity, as failed tasks of the list, each with the fix it offers.
 *
 * A warning shows only on the page of its plugin. An item whose command the window has no handler
 * for is listed without a fix, and so is one that turns on a plugin that is on already.
 */
import { getPluginText, type CommandsHost } from '@numen/plugin-host'
import { isHealthActionOffered, type PluginHealthItem } from '@/entities/plugin'
import type { Task } from '@/entities/window'

/**
 * What the health tasks read of the window: its commands and their titles, the plugin names, and
 * which plugins are on.
 */
export interface HealthTaskDeps {
  readonly commands: Pick<CommandsHost, 'getIds' | 'run'>
  readonly getCommandTitle: (command: string) => string
  readonly getPluginName: (pluginId: string) => string
  readonly isPluginEnabled: (pluginId: string) => boolean
}

const HEALTH_TASK_PREFIX = 'health:'

const getTaskId = (item: PluginHealthItem): string =>
  `${HEALTH_TASK_PREFIX}${item.pluginId}:${item.key}`

const getOfferedAction = (
  item: PluginHealthItem | undefined,
  deps: Pick<HealthTaskDeps, 'commands' | 'isPluginEnabled'>,
) => {
  const action = item?.action
  const gate = {
    canRunCommand: (command: string) => deps.commands.getIds().includes(command),
    isPluginEnabled: deps.isPluginEnabled,
  }
  return isHealthActionOffered(action, gate) ? action : undefined
}

const getActionLabel = (item: PluginHealthItem, deps: HealthTaskDeps): string => {
  const action = getOfferedAction(item, deps)
  if (!action) return ''
  return (
    getPluginText(item.pluginId, action.title, item.params) || deps.getCommandTitle(action.command)
  )
}

/** The failed tasks of the items at error severity, in the order the core lists them. */
export function getHealthTasks(
  items: readonly PluginHealthItem[],
  deps: HealthTaskDeps,
): readonly Task[] {
  return items
    .filter((item) => item.severity === 'error')
    .map((item) => {
      const name = deps.getPluginName(item.pluginId)
      const label = getActionLabel(item, deps)
      return {
        id: getTaskId(item),
        label: name,
        about: getPluginText(item.pluginId, item.detail, item.params),
        progress: { completedCount: 0, total: 0, counting: 'items' },
        error: getPluginText(item.pluginId, item.text, item.params),
        source: { isUserStarted: false, pluginId: item.pluginId, pluginName: name },
        params: {},
        isCancellable: false,
        kind: 'work',
        action: label ? { label } : undefined,
      }
    })
}

/** Runs the fix of the item the task of the id lists; a task of no item, or of no fix, runs nothing. */
export async function runHealthAction(
  id: string,
  items: readonly PluginHealthItem[],
  deps: Pick<HealthTaskDeps, 'commands' | 'isPluginEnabled'>,
): Promise<void> {
  const action = getOfferedAction(
    items.find((item) => getTaskId(item) === id),
    deps,
  )
  if (!action) return
  await deps.commands.run(action.command, undefined, undefined, action.values)
}
