/** Model discovery and the selection of each chat tab. */
import { computed, shallowRef, watch, type Ref } from 'vue'
import type {
  ConnectionHost,
  ConnectionPreferredRow,
  ConnectionRow,
  ConnectionRowOption,
  ConnectionRowOptionsRequest,
} from '@numen/plugin-sdk'
import { acp } from '@numen/plugin-sdk/contracts'
import type { AgentModelOption, ReasoningLevelOption } from '../message-composer'

const MODELS = 'llm.models'
const REASONING = 'llm.reasoning'

const getField = (row: ConnectionRow, optionsFrom: string) =>
  row.fields.find((field) => field.optionsFrom === optionsFrom)

const getFieldKey = (row: ConnectionRow, optionsFrom: string): string =>
  getField(row, optionsFrom)?.key ?? ''

/**
 * The titles of the model of a row that names none: the agent chooses its own model, or, where the type
 * requires one, the person has to choose it.
 */
interface UnnamedModelTitles {
  readonly defaultModel: string
  readonly chooseModel: string
}

/**
 * One agent: the first row of its connection, and the models it offers with that row's model first.
 * `isListed` is false until its connection answered which models it has. `isFailed` is true where its
 * connection could not list them; the next open of a picker asks again.
 */
interface Agent {
  readonly row: ConnectionRow
  readonly models: readonly AgentModelOption[]
  readonly isListed: boolean
  readonly isFailed: boolean
}

/** An agent and a model the person chose. */
export interface ModelChoice {
  readonly agentId: string
  readonly modelId: string
}

/**
 * The shared model catalog and the last model chosen in this window.
 */
export interface AgentList {
  readonly agents: Readonly<Ref<readonly Agent[] | null>>
  readonly isReloadingRows: Readonly<Ref<boolean>>
  readonly reload: () => Promise<void>
  readonly listModels: () => Promise<void>
  readonly lastChoice: Ref<ModelChoice | null>
}

async function askOptions(
  connections: ConnectionHost,
  request: Omit<ConnectionRowOptionsRequest, 'operation'>,
): Promise<readonly ConnectionRowOption[]> {
  if (!request.field || !connections.listRowOptions) return []
  return connections.listRowOptions({ operation: acp.OPERATION_TASK, ...request })
}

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

function listRowModels(
  listed: readonly ConnectionRowOption[],
  current: string,
  createOption: (id: string, title: string) => AgentModelOption,
) {
  const models = listed
    .filter((one) => one.value !== current)
    .map((one) => createOption(one.value, one.title || one.value))
  const own = createOption(current, listed.find((one) => one.value === current)?.title || current)
  if (own.isAvailable || !models.length) models.unshift(own)
  return models
}

function createAgent(
  row: ConnectionRow,
  listed: readonly ConnectionRowOption[] | undefined,
  isFailed: boolean,
  titles: UnnamedModelTitles,
): Agent {
  const field = getField(row, MODELS)
  const current = row.options[field?.key ?? ''] ?? ''
  const unnamedTitle = field?.isRequired ? titles.chooseModel : titles.defaultModel
  const createOption = (modelId: string, modelTitle: string): AgentModelOption => ({
    agentId: row.connectionId,
    agentTitle: row.connectionName,
    modelId,
    modelTitle: modelTitle || unnamedTitle,
    isAvailable: !!modelId || !field?.isRequired,
  })
  const models = listRowModels(listed ?? [], current, createOption)
  return {
    row,
    models,
    isListed: listed !== undefined,
    isFailed: listed === undefined && isFailed,
  }
}

const listModelOptions = (connections: ConnectionHost, row: ConnectionRow) =>
  askOptions(connections, {
    connectionId: row.connectionId,
    field: getFieldKey(row, MODELS),
    options: row.options,
  })

/**
 * Lists the agents again on each reload; an answer that comes after a later reload is dropped. An agent
 * whose models were listed before keeps them until its new answer comes, and keeps them where that
 * answer fails.
 */
export function createAgentList(
  connections: ConnectionHost,
  titles: UnnamedModelTitles,
): AgentList {
  const agents = shallowRef<readonly Agent[] | null>(null)
  const isReloadingRows = shallowRef(false)
  const lastChoice = shallowRef<ModelChoice | null>(null)
  const listedModels = new Map<string, readonly ConnectionRowOption[]>()
  const failedModels = new Set<string>()
  let latest = 0
  let isLoading = false

  const reload = async () => {
    if (!connections.listRows) return
    const request = ++latest
    isLoading = true
    isReloadingRows.value = true
    let rows: readonly ConnectionRow[]
    try {
      const all = await connections.listRows(acp.OPERATION_TASK)
      rows = all.filter(
        (row, index) => all.findIndex((one) => one.connectionId === row.connectionId) === index,
      )
    } catch {
      if (request === latest) {
        agents.value = null
        isReloadingRows.value = false
        isLoading = false
      }
      return
    }
    if (request !== latest) return
    const update = () => {
      agents.value = rows.map((row) =>
        createAgent(
          row,
          listedModels.get(row.connectionId),
          failedModels.has(row.connectionId),
          titles,
        ),
      )
    }
    update()
    isReloadingRows.value = false
    await Promise.all(
      rows.map(async (row) => {
        try {
          const listed = await listModelOptions(connections, row)
          if (request !== latest) return
          listedModels.set(row.connectionId, listed)
          failedModels.delete(row.connectionId)
        } catch {
          if (request !== latest) return
          failedModels.add(row.connectionId)
        }
        update()
      }),
    )
    if (request === latest) isLoading = false
  }

  const listModels = async () => {
    const hasEmptyCatalog = agents.value?.some(
      ({ row }) => getField(row, MODELS) && listedModels.get(row.connectionId)?.length === 0,
    )
    if (
      isLoading ||
      (agents.value &&
        !agents.value.some(({ row }) => failedModels.has(row.connectionId)) &&
        !hasEmptyCatalog)
    )
      return
    await reload()
  }

  return { agents, isReloadingRows, reload, listModels, lastChoice }
}

/**
 * The agent, model and reasoning level of one conversation. It starts with the agent and the model chosen
 * last; until the person chooses one, the choice in force is the first agent with the model of its row,
 * which is who answers while the rows are asked in their order.
 */
export function useAgentChoice(connections: ConnectionHost, list: AgentList) {
  const chosen = shallowRef<ModelChoice | null>(list.lastChoice.value)
  const chosenReasoning = shallowRef<string | null>(null)
  const reasoningLevels = shallowRef<readonly ReasoningLevelOption[]>([])
  const reasoningRetry = shallowRef(0)
  let canRetryReasoning = false

  const agents = computed(() => list.agents.value ?? [])
  const options = computed(() =>
    agents.value.flatMap((agent) => {
      const saved = chosen.value
      if (
        !saved?.modelId ||
        agent.row.connectionId !== saved.agentId ||
        agent.models.some((one) => one.modelId === saved.modelId)
      )
        return agent.models
      return [
        ...agent.models,
        {
          agentId: saved.agentId,
          agentTitle: agent.row.connectionName,
          modelId: saved.modelId,
          modelTitle: saved.modelId,
          isAvailable: true,
        },
      ]
    }),
  )
  const isAgentMissing = computed(() => list.agents.value?.length === 0)
  const pendingAgentIds = computed(() =>
    agents.value
      .filter((agent) => !agent.isListed && !agent.isFailed)
      .map((agent) => agent.row.connectionId),
  )
  const failedAgentIds = computed(() =>
    agents.value.filter((agent) => agent.isFailed).map((agent) => agent.row.connectionId),
  )

  const current = computed<ModelChoice | null>(() => {
    const saved = chosen.value
    if (saved && agents.value.some((agent) => agent.row.connectionId === saved.agentId))
      return saved
    const first = options.value.find((option) => option.isAvailable) ?? options.value[0]
    return first ? { agentId: first.agentId, modelId: first.modelId } : null
  })
  const currentRow = computed(
    () => agents.value.find((agent) => agent.row.connectionId === current.value?.agentId)?.row,
  )

  /** The values of the row fields the turns of the current choice carry, the reasoning level aside. */
  const getModelOptions = (row: ConnectionRow, modelId: string): Record<string, string> => {
    const options = { ...row.options }
    const field = getFieldKey(row, MODELS)
    if (field && modelId) options[field] = modelId
    else if (field) delete options[field]
    return options
  }

  const isRowModel = computed(() => {
    const row = currentRow.value
    return !!row && (row.options[getFieldKey(row, MODELS)] ?? '') === current.value?.modelId
  })

  const selectedReasoningId = computed(() => {
    if (chosen.value?.agentId === current.value?.agentId && chosenReasoning.value !== null)
      return chosenReasoning.value
    const row = currentRow.value
    if (!row || !isRowModel.value) return ''
    return row.options[getFieldKey(row, REASONING)] ?? ''
  })

  function resetReasoningLevels() {
    const stored = selectedReasoningId.value
    reasoningLevels.value = stored ? [{ id: stored, title: stored }] : []
  }

  function applyReasoningLevels(levels: readonly ReasoningLevelOption[] | undefined) {
    canRetryReasoning = !levels?.length
    if (levels) reasoningLevels.value = levels
  }

  const stopReasoning = watch(
    [currentRow, () => current.value?.modelId, () => reasoningRetry.value],
    async ([row, modelId], [previousRow, previousModelId], onCleanup) => {
      let isStale = false
      onCleanup(() => {
        isStale = true
      })
      canRetryReasoning = false
      if (!row || modelId === undefined) {
        reasoningLevels.value = []
        return
      }
      const field = getFieldKey(row, REASONING)
      if (!field) {
        reasoningLevels.value = []
        return
      }
      if (row.connectionId !== previousRow?.connectionId || modelId !== previousModelId) {
        resetReasoningLevels()
      }
      if (!connections.listRowOptions) return
      const levels = await listReasoningLevels(connections, {
        connectionId: row.connectionId,
        field,
        options: getModelOptions(row, modelId),
      })
      if (!isStale) applyReasoningLevels(levels)
    },
    { immediate: true },
  )

  /** Retry unavailable catalogs when a picker opens. */
  const listChoices = async (): Promise<void> => {
    if (canRetryReasoning) reasoningRetry.value++
    await list.listModels()
  }

  const selectModel = (option: AgentModelOption) => {
    chosen.value = { agentId: option.agentId, modelId: option.modelId }
    list.lastChoice.value = chosen.value
    chosenReasoning.value = null
  }

  /**
   * Takes the agent and the model a conversation saved before a restart, and as the choice of a new
   * conversation where none was made since.
   */
  const restoreChoice = (saved: ModelChoice, reasoningId?: string) => {
    chosen.value = saved
    list.lastChoice.value ??= saved
    chosenReasoning.value = reasoningId ?? null
  }

  const selectReasoningLevel = (id: string) => {
    chosen.value = current.value
    chosenReasoning.value = id
  }

  /** Explicit selections and discovered defaults carry their model on the request. */
  const getPreferredRow = (): ConnectionPreferredRow | undefined => {
    const choice = current.value
    const row = currentRow.value
    if (!chosen.value && isRowModel.value && row === agents.value[0]?.row) return undefined
    if (!choice || !row) return undefined
    const options = getModelOptions(row, choice.modelId)
    const field = getFieldKey(row, REASONING)
    if (field && selectedReasoningId.value) options[field] = selectedReasoningId.value
    else if (field) delete options[field]
    return { connectionId: row.connectionId, options, isExclusive: true }
  }

  return {
    offered: { options, reasoningLevels, isAgentMissing, pendingAgentIds, failedAgentIds },
    selected: {
      agentId: computed(() => current.value?.agentId ?? ''),
      modelId: computed(() => current.value?.modelId ?? ''),
      reasoningId: selectedReasoningId,
      canSubmit: computed(
        () =>
          !connections.listRows ||
          (!list.isReloadingRows.value &&
            options.value.some(
              (one) =>
                one.isAvailable &&
                one.agentId === current.value?.agentId &&
                one.modelId === current.value.modelId,
            )),
      ),
    },
    stopReasoning,
    listChoices,
    selectModel,
    selectReasoningLevel,
    persistence: {
      restoreChoice,
      getChosen: (): (ModelChoice & { readonly reasoningId?: string }) | null => {
        const model = chosen.value
        if (!model || chosenReasoning.value === null) return model
        return { ...model, reasoningId: chosenReasoning.value }
      },
    },
    getPreferredRow,
  }
}

/** What one conversation offers to choose from and has chosen. */
export type AgentChoice = ReturnType<typeof useAgentChoice>
