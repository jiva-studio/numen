/**
 * The connections the person made and the kinds of connection the plugins provide, as the core holds
 * them. A value of a secret goes to the core once and is not kept here.
 */
import { computed, shallowRef } from 'vue'
import type { Result } from '@numen/result'
import type { MessageWriter } from '@/shared/model/notices/messages'
import { createRemoteCalls } from '@/shared/model/remote/createRemoteCalls'
import type { ConnectionApi } from '../api/connections'
import type {
  ConnectionChange,
  ConnectionDraft,
  ConnectionFailure,
  ConnectionInfo,
  ConnectionTypeInfo,
  OperationTitles,
} from '../lib/types'
import { t } from '@/shared/lib/t'
import { describeFailure } from '../lib/describeFailure'
import { makeConnectionName } from '../lib/connectionName'
import { translateConnectionType, translateOperationTitles } from './translatedConnections'

export function createConnectionStore(api: ConnectionApi, notify: MessageWriter) {
  const connections = shallowRef<readonly ConnectionInfo[]>([])
  const types = shallowRef<readonly ConnectionTypeInfo[]>([])
  const operationTitles = shallowRef<OperationTitles>({})
  let hasLoaded = false
  const remote = createRemoteCalls<ConnectionFailure>(
    {
      get loadFailed() {
        return t('connections.loadFailed')
      },
      describeFailure,
    },
    notify,
  )

  /** Reads the types and the connections again. A failed read keeps what the store held. */
  const load = async (): Promise<void> => {
    hasLoaded = true
    await remote.load(
      () => Promise.all([api.listConnectionTypes(), api.listConnections()]),
      ([readTypes, readConnections]) => {
        types.value = readTypes.types
        operationTitles.value = readTypes.operationTitles
        connections.value = readConnections
      },
    )
  }

  /** Reads again where a page has read before: a window that never showed the connections reads none. */
  const reload = async (): Promise<void> => {
    if (hasLoaded) await load()
  }

  const run = <T>(
    operation: () => Promise<Result<T, ConnectionFailure>>,
    typeId?: string,
  ): Promise<Result<T, string>> =>
    remote.run(operation, {
      onValue: load,
      onFailure: async (failure) => {
        if (failure.error === 'staleRevision') await load()
      },
      describe: (failure) =>
        describeFailure(
          failure,
          translatedTypes.value.find((one) => one.id === typeId),
        ),
    })

  const translatedTypes = computed(() => types.value.map(translateConnectionType))

  const getDefaultName = (typeId: string): string => {
    const title = translatedTypes.value.find((one) => one.id === typeId)?.title
    return title === undefined ? '' : makeConnectionName(title, connections.value)
  }

  return {
    connections,
    types: translatedTypes,
    operationTitles: computed(() => translateOperationTitles(operationTitles.value, types.value)),
    load,
    reload,
    create: (draft: ConnectionDraft) =>
      run(
        () =>
          api.createConnection({
            ...draft,
            name: draft.name.trim() || getDefaultName(draft.typeId),
          }),
        draft.typeId,
      ),
    update: (change: ConnectionChange) =>
      run(
        () => api.updateConnection(change),
        connections.value.find((one) => one.id === change.id)?.typeId,
      ),
    delete: (id: string) => run(() => api.deleteConnection(id)),
  }
}
export type ConnectionStore = ReturnType<typeof createConnectionStore>
