import { shallowRef, watch, type Ref } from 'vue'
import type { ConnectionHost, ConnectionRow, ConnectionRowOptionsRequest } from '@numen/plugin-sdk'
import type { ReasoningLevelOption } from '../message-composer'
import { askOptions, getFieldKey, REASONING } from './rowFields'

async function listReasoningLevels(
  connections: ConnectionHost,
  request: Omit<ConnectionRowOptionsRequest, 'operation'>,
): Promise<readonly ReasoningLevelOption[] | undefined> {
  try {
    const listed = await askOptions(connections, request)
    return listed.map((one) => ({ id: one.value, title: one.title || one.value }))
  } catch {
    return undefined
  }
}

export interface ReasoningLevelsSource {
  readonly currentRow: Readonly<Ref<ConnectionRow | undefined>>
  readonly getModelId: () => string | undefined
  readonly getModelOptions: (row: ConnectionRow, modelId: string) => Record<string, string>
  /** The level in force before the levels are listed, which is offered alone until they are. */
  readonly getSelectedId: () => string
}

/**
 * The reasoning levels the connection of the current row offers for the current model. They are listed again
 * when the row or the model changes, and when a picker retries after a list that came back empty or failed.
 */
export function useReasoningLevels(connections: ConnectionHost, source: ReasoningLevelsSource) {
  const { currentRow, getModelId, getModelOptions, getSelectedId } = source
  const levels = shallowRef<readonly ReasoningLevelOption[]>([])
  const retry = shallowRef(0)
  let canRetry = false

  function resetLevels(): void {
    const stored = getSelectedId()
    levels.value = stored ? [{ id: stored, title: stored }] : []
  }

  function applyLevels(listed: readonly ReasoningLevelOption[] | undefined): void {
    canRetry = !listed?.length
    if (listed) levels.value = listed
  }

  const stop = watch(
    [currentRow, getModelId, () => retry.value],
    async ([row, modelId], [previousRow, previousModelId], onCleanup) => {
      let isStale = false
      onCleanup(() => {
        isStale = true
      })
      canRetry = false
      if (!row || modelId === undefined) {
        levels.value = []
        return
      }
      const field = getFieldKey(row, REASONING)
      if (!field) {
        levels.value = []
        return
      }
      if (row.connectionId !== previousRow?.connectionId || modelId !== previousModelId) {
        resetLevels()
      }
      if (!connections.listRowOptions) return
      const listed = await listReasoningLevels(connections, {
        connectionId: row.connectionId,
        field,
        options: getModelOptions(row, modelId),
      })
      if (!isStale) applyLevels(listed)
    },
    { immediate: true },
  )

  return {
    levels,
    stop,
    retryIfUnavailable: (): void => {
      if (canRetry) retry.value++
    },
  }
}
