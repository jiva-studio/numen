/** The deletion of the history of the phone of a story: the vaults it was asked for. */
import { Code, ConnectError } from '@connectrpc/connect'
import { createPluginDataRpc } from '@numen/core-client'
import { createCoreTransport } from '@numen/core-client/testing'

export function createStoryHistoryData(isDeleteFailing: boolean) {
  const deleted: string[] = []
  const data = createPluginDataRpc(
    createCoreTransport({
      pluginData: {
        deletePluginData: (request, context) => {
          if (isDeleteFailing) throw new ConnectError('the core stopped', Code.Unknown)
          const vault = context.requestHeader.get('Numen-Vault')
          if (request.pluginId !== 'history' || vault === null)
            throw new ConnectError('the vault changed', Code.FailedPrecondition)
          deleted.push(vault)
          return {}
        },
      },
    }),
  )
  return { data, deleted }
}
