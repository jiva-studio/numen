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
import { formatError, formatErrorCode } from '@/shared/api/errors'
import type { AgentClients } from '@/shared/api/clients'
import type { Agent, AgentModel, LiveTurn, Reply } from '../lib/chat'
import { WORDS } from '../words'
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

/** The kinds of a tool call that change the vault: the thing the agent did. */
const CHANGES: readonly acp.ToolKind[] = [acp.ToolKind.EDIT, acp.ToolKind.DELETE, acp.ToolKind.MOVE]

/** What one tool call says: the step line and the note it works on. */
interface Step {
  readonly line: string
  readonly path: string
}

/**
 * The reply so far: its text, the step running now, the changes the agent started, and the last one that completed;
 * a call that failed changed nothing.
 */
interface TaskState {
  text: string
  step: string
  done: Step | null
  readonly started: Map<string, Step>
}

const readStep = (call: acp.ToolCall): Step => ({
  line: [call.title.replaceAll('_', ' '), call.content[0] ?? ''].filter(Boolean).join(' '),
  path: call.locations[0]?.path ?? '',
})

function readFrame(
  frame: acp.TaskFrame,
  state: TaskState,
  measurements: ReturnType<typeof createTaskMeasurements>,
): void {
  const { update } = frame
  if (update.case === 'agentMessageChunk') {
    state.text += update.value.text
    state.step = ''
    if (update.value.text.trim() !== '') measurements.receiveText()
  } else if (update.case === 'toolCall') {
    const step = readStep(update.value)
    const isWrite = CHANGES.includes(update.value.kind)
    state.step = step.line
    if (isWrite) state.started.set(update.value.toolCallId, step)
    measurements.startTool(update.value.toolCallId, isWrite)
  } else if (update.case === 'toolCallUpdate') {
    const { toolCallId, status } = update.value
    const isSuccessful = status === acp.ToolCallStatus.COMPLETED
    const step = state.started.get(toolCallId)
    if (step && isSuccessful) state.done = step
    if (isSuccessful || status === acp.ToolCallStatus.FAILED) {
      state.started.delete(toolCallId)
      measurements.finishTool(toolCallId, isSuccessful)
    }
  }
}

const addLine = (text: string, line: string): string =>
  text.trim() === '' ? line : `${text}\n\n${line}`

const readUnavailableLine = (reason: string): string =>
  reason === '' || reason === BARE_UNAVAILABLE ? WORDS.notAnswered : reason

/** The line Numen Compute reports about its reached chat limit, or nothing when it reports none. */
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

async function runTask(
  client: ConnectionCallClient,
  request: acp.TaskRequest,
  model: AgentModel,
  show: (live: LiveTurn) => void,
): Promise<Result<Reply, ConnectionCallFailure>> {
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
  const state: TaskState = { text: '', step: '', done: null, started: new Map() }
  try {
    for (;;) {
      const next = await frames.next()
      if (next.done !== true) {
        readFrame(fromBinary(acp.TaskFrameSchema, next.value), state, measurements)
        show({ step: state.step, text: state.text, isRunning: true })
        continue
      }
      const { text, done } = state
      show({ step: '', text, isRunning: false })
      if (!next.value.ok) return asFailure(next.value.error)
      const { stopReason } = fromBinary(acp.TaskDoneSchema, next.value.value)
      const said =
        stopReason === acp.StopReason.MAX_TURN_REQUESTS ? addLine(text, WORDS.stepLimit) : text
      const run = request.toolContext[RUN_CONTEXT] ?? ''
      return asValue(
        done ? { text: said, action: done.line, path: done.path, run } : { text: said },
      )
    }
  } finally {
    measurements.publish()
  }
}

/** The agent over the connection calls of the core, and the undo of its runs over the history of the core. */
export function createAgentApi(clients: AgentClients, readLimitLine: ReadLimitLine): Agent {
  const client = createConnectionCallClient(clients.connectionCalls)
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
          [RUN_CONTEXT]: crypto.randomUUID(),
          ...(question.screen
            ? {
                [SCREEN_CONTEXT]: JSON.stringify({
                  kind: question.screen.kind,
                  notePath: question.screen.notePath,
                }),
              }
            : {}),
        },
      })
      try {
        const reply = await runTask(client, request, question.model, show)
        return reply.ok ? reply : asFailure(await getFailureLine(reply.error, readLimitLine))
      } catch (error) {
        show({ step: '', text: '', isRunning: false })
        return asFailure(formatError(error))
      }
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
