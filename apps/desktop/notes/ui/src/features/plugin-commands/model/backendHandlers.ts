/**
 * The handlers of shared commands that run in their plugins' backends: the declarations the core
 * lists with the name of each plugin, the items the core lists for one, and a run of one that writes its message and opens the
 * file it returns, or rejects with a ReportedError of the plugin's message, which the caller of the run reports.
 */
import {
  getPluginText,
  type CommandItem,
  type HandlerDeclaration,
  type HostCommands,
} from '@numen/plugin-host'
import type { DeclaredCommandsApi } from '@/entities/plugin'
import type { MessageWriter } from '@/shared/model/notices/messages'
import { ReportedError } from '@numen/result'

export interface BackendHandlersDeps {
  readonly getHandlers: () => readonly HandlerDeclaration[] | undefined
  readonly getPluginName: (pluginId: string) => string
  readonly list: (
    command: { readonly pluginId: string; readonly id: string },
    path: string,
  ) => Promise<readonly CommandItem[] | undefined>
  readonly run: DeclaredCommandsApi['runDeclaredHandler']
  readonly writeMessage: MessageWriter
  readonly openFile: (path: string) => Promise<void>
}

export function createBackendHandlers(
  deps: BackendHandlersDeps,
): Required<
  Pick<HostCommands, 'getHandlerDeclarations' | 'listBackendHandlerItems' | 'runBackendHandler'>
> {
  return {
    getHandlerDeclarations: () =>
      deps.getHandlers()?.map((one) => ({ ...one, pluginName: deps.getPluginName(one.pluginId) })),
    listBackendHandlerItems: (pluginId, command, target) =>
      deps.list({ pluginId, id: command }, target.path),
    runBackendHandler: async ({ pluginId, command, target, itemId, values }) => {
      const outcome = await deps.run(
        { pluginId, command },
        {
          path: target.path,
          values: values ?? {},
          ...(itemId === undefined ? {} : { itemId }),
        },
      )
      const source = { pluginId: outcome.pluginId ?? pluginId, params: outcome.params }
      if (!outcome.ok) {
        throw new ReportedError(getPluginText(source.pluginId, outcome.error, source.params))
      }
      const { message, openedPath } = outcome.value
      if (message) deps.writeMessage(message, 'info', { source })
      if (openedPath) await deps.openFile(openedPath)
    },
  }
}
