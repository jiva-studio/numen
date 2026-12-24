/**
 * The agent the core runs: a message goes to the operation acp.task of the shell through the connection calls of the
 * core, and the models it answers with are the options of the row of the agent. A run that changed notes is undone
 * through the history of the core.
 */
import { create, fromBinary, toBinary } from '@bufbuild/protobuf'
import {
  createConnectionCallClient,
  type ConnectionCallClient,
  type ConnectionCallFailure,
} from '@numen/core-client'
import { acp } from '@numen/plugin-sdk/contracts'
import { asFailure, asValue, type Result } from '@numen/result'
import { getNow } from '@numen/ui'
import { formatError, formatErrorCode } from '@/shared/api/errors'
import type { AgentClients } from '@/shared/api/clients'
import type { Agent, AgentModel, LiveTurn } from '../lib/chat'
import { WORDS } from '../words'
import { readRunReply } from './runChanges'
import { createTaskMeasurements } from './taskMeasurements'

/** The rows of the shell answer the operation; the core uses the connections it detected. */
const SHELL = 'app'

/** The row field whose values are the models of the agent. */
const MODELS = 'llm.models'
const SCREEN_CONTEXT = 'app/screen'

/** The reason words the core gives a row that failed for no reason it can name. */
const BARE_UNAVAILABLE = 'unavailable'

/** The key of the tool context that names the run of one question, which the core records the writes under. */
const RUN_CONTEXT = 'app/run'
const CHAT_CONTEXT = 'app/chatId'

/** The kinds of a tool call that change the vault. */
const CHANGES: readonly acp.ToolKind[] = [acp.ToolKind.EDIT, acp.ToolKind.DELETE, acp.ToolKind.MOVE]

/** The line that ends an answer an own limit of the agent or the model stopped. */
const LIMIT_WORDS: ReadonlyMap<acp.StopReason, string> = new Map([
  [acp.StopReason.MAX_TOKENS, WORDS.lengthLimit],
  [acp.StopReason.MAX_TURN_REQUESTS, WORDS.stepLimit],
])

/**
 * The reply so far: its text, the message its last part belongs to, the step running now, the calls that change notes
 * by their ids, and whether one of them completed.
 */
interface TaskState {
  text: string
  isStopped: boolean
  messageId: string
  step: string
  hasChanged: boolean
  readonly changeCalls: Set<string>
}

const addLine = (text: string, line: string): string =>
  text.trim() === '' ? line : `${text}\n\n${line}`

const readStep = (call: acp.ToolCall): string =>
  [call.title.replaceAll('_', ' '), call.content[0] ?? ''].filter(Boolean).join(' ')

function addText(state: TaskState, { messageId, text }: acp.MessageChunk): void {
  const isNextMessage = messageId !== state.messageId && state.text.trim() !== ''
  state.text = isNextMessage ? addLine(state.text, text) : state.text + text
  state.messageId = messageId
}

function readFrame(
  frame: acp.TaskFrame,
  state: TaskState,
  measurements: ReturnType<typeof createTaskMeasurements>,
): void {
  const { update } = frame
  if (update.case === 'agentMessageChunk') {
    addText(state, update.value)
    state.step = ''
    if (update.value.text.trim() !== '') measurements.receiveText()
  } else if (update.case === 'toolCall') {
    const isWrite = CHANGES.includes(update.value.kind)
    state.step = readStep(update.value)
    if (isWrite) state.changeCalls.add(update.value.toolCallId)
    measurements.startTool(update.value.toolCallId, isWrite)
  } else if (update.case === 'toolCallUpdate') {
    const { toolCallId, status } = update.value
    const isSuccessful = status === acp.ToolCallStatus.COMPLETED
    if (isSuccessful && state.changeCalls.has(toolCallId)) state.hasChanged = true
    if (isSuccessful || status === acp.ToolCallStatus.FAILED)
      measurements.finishTool(toolCallId, isSuccessful)
  }
}

const readUnavailableLine = (reason: string): string =>
  reason === '' || reason === BARE_UNAVAILABLE ? WORDS.notAnswered : reason

/** The line Numen Compute reports about its reached limit, or nothing when it reports none. */
type ReadLimitLine = () => Promise<string | undefined>

async function getFailureLine(
  failure: ConnectionCallFailure,
  readLimitLine: ReadLimitLine,
): Promise<string> {
  if (failure.error === 'noConnection') return WORDS.noConnection
  const last = failure.failures.at(-1)
  switch (last?.code) {
    case 'rateLimited':
      return (await readLimitLine()) ?? WORDS.limitReached
    case 'rejectedKey':
      return WORDS.notSignedIn
    case 'paymentRequired':
      return WORDS.modelNotInPlan
    case 'unavailable':
      return readUnavailableLine(last.reason)
    default:
      return failure.message || WORDS.notStarted
  }
}

interface Task {
  readonly request: acp.TaskRequest
  readonly model: AgentModel
  readonly state: TaskState
}

async function runTask(
  client: ConnectionCallClient,
  { request, model, state }: Task,
  show: (live: LiveTurn) => void,
): Promise<Result<string, ConnectionCallFailure>> {
  const measurements = createTaskMeasurements()
  const frames = client.call(
    {
      pluginId: SHELL,
      operation: acp.OPERATION_TASK,
      payload: toBinary(acp.TaskRequestSchema, request),
    },
    {
      priority: 'interactive',
      preferred: { connectionId: model.connectionId, options: { model: model.value } },
    },
  )
  try {
    for (;;) {
      const next = await frames.next()
      if (next.done !== true) {
        readFrame(fromBinary(acp.TaskFrameSchema, next.value), state, measurements)
        show({ step: state.step, text: state.text, isRunning: true })
        continue
      }
      const { text } = state
      show({ step: '', text, isRunning: false })
      if (!next.value.ok) {
        state.isStopped = next.value.error.error === 'stopped'
        return next.value
      }
      const { stopReason } = fromBinary(acp.TaskDoneSchema, next.value.value)
      state.isStopped = stopReason === acp.StopReason.CANCELED
      const limit = LIMIT_WORDS.get(stopReason)
      return asValue(limit ? addLine(text, limit) : text)
    }
  } finally {
    measurements.publish()
  }
}

const createTaskState = (): TaskState => ({
  text: '',
  isStopped: false,
  messageId: '',
  step: '',
  hasChanged: false,
  changeCalls: new Set(),
})

/** The agent over the connection calls of the core, and the undo of its runs over the history of the core. */
export function createAgentApi(clients: AgentClients, readLimitLine: ReadLimitLine): Agent {
  const client = createConnectionCallClient(clients.connectionCalls)

  async function answer(
    task: Task,
    show: (live: LiveTurn) => void,
  ): Promise<Result<string, string>> {
    try {
      const answered = await runTask(client, task, show)
      if (answered.ok) return answered
      return asFailure(await getFailureLine(answered.error, readLimitLine))
    } catch (error) {
      show({ step: '', text: '', isRunning: false })
      return asFailure(formatError(error))
    }
  }

  return {
    undo: async (vaultId, run) => {
      try {
        const response = await clients.history.undoRun({ vaultId, run })
        if (response.error) return asFailure(formatErrorCode(response.error))
        return asValue({ undone: response.undone, kept: response.kept })
      } catch {
        return asFailure(WORDS.undoFailed)
      }
    },
    ask: async (question, show) => {
      const request = create(acp.TaskRequestSchema, {
        prompt: question.text,
        conversation: question.chatId,
        vaultId: question.vaultId,
        toolContext: {
          [CHAT_CONTEXT]: question.chatId,
          [RUN_CONTEXT]: question.runId ?? crypto.randomUUID(),
          ...(question.screen ? { [SCREEN_CONTEXT]: JSON.stringify(question.screen) } : {}),
        },
      })
      const run = {
        vaultId: question.vaultId,
        run: request.toolContext[RUN_CONTEXT] ?? '',
        startedAt: getNow(),
      }
      const state = createTaskState()
      const answered = await answer({ request, model: question.model, state }, show)
      const change =
        state.changeCalls.size > 0
          ? await readRunReply(clients.history, run, state.hasChanged)
          : undefined
      if (state.isStopped) return asValue({ text: state.text, isStopped: true, ...change })
      if (answered.ok) return asValue({ text: answered.value, ...change })
      if (!change) return answered
      if (!question.runId) return asValue({ text: answered.error, ...change })
      return asValue({ text: [state.text, answered.error].filter(Boolean).join('\n'), failure: answered.error, ...change })
    },
    listModels: async () => {
      try {
        const models: AgentModel[] = []
        for (const row of await client.listRows(SHELL, acp.OPERATION_TASK)) {
          const field = row.fields.find((one) => one.optionsFrom === MODELS)
          if (!field) continue
          const options = await client.listRowOptions({
            pluginId: SHELL,
            operation: acp.OPERATION_TASK,
            connectionId: row.connectionId,
            field: field.key,
            options: row.options,
          })
          for (const one of options)
            models.push({ connectionId: row.connectionId, value: one.value, title: one.title })
        }
        return asValue(models)
      } catch (error) {
        return asFailure(formatError(error))
      }
    },
  }
}
