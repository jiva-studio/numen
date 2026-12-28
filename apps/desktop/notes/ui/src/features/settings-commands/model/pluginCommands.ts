/**
 * The command that turns a plugin on. A health item of a plugin offers it as its fix, with the plugin
 * to turn on as its value `plugin`; the palette offers no row for it.
 */
import { type FeatureCommands } from '@/entities/command'
import { COMMAND, type CommandInvocation } from '@/shared/model/command'
import { formatError } from '@/shared/api/errors'
import type { MessageWriter } from '@/shared/model/notices/messages'
import { t } from '@/shared/lib/t'

/** What the commands over the plugins use of the window. */
export interface PluginCommandsDeps {
  readonly enablePlugin: (pluginId: string) => Promise<void>
  readonly writeMessage: MessageWriter
}

const enablePluginCommand = async (
  invocation: CommandInvocation,
  deps: PluginCommandsDeps,
): Promise<void> => {
  const pluginId = invocation.values?.['plugin'] ?? ''
  if (pluginId === '') return
  try {
    await deps.enablePlugin(pluginId)
  } catch (error) {
    deps.writeMessage(formatError(error), 'error')
  }
}

export const createPluginCommands = (deps: PluginCommandsDeps): FeatureCommands => {
  const handlers: FeatureCommands['handlers'] = {
    [COMMAND.enablePlugin]: (invocation) => enablePluginCommand(invocation, deps),
  }
  const commands: FeatureCommands['commands'] = [
    {
      id: COMMAND.enablePlugin,
      get text() {
        return t('commands.enablePlugin')
      },
      group: 'settings',
      isAvailable: () => false,
    },
  ]
  return { commands, handlers }
}
