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

/** The line that ends an answer an own limit of the agent or the model stopped. */
const LIMIT_WORDS: ReadonlyMap<acp.StopReason, string> = new Map([
  [acp.StopReason.MAX_TOKENS, WORDS.lengthLimit],
  [acp.StopReason.MAX_TURN_REQUESTS, WORDS.stepLimit],
])

/** What one tool call says: the step line and the note it works on. */
interface Step {
  readonly line: string
  readonly path: string
}

/**
 * The reply so far: its text, the message its last part belongs to, the step running now, the changes the agent
 * started, and the last one that completed; a call that failed changed nothing.
 */
interface TaskState {
  text: string
  messageId: string
  step: string
  done: Step | null
  readonly started: Map<string, Step>
}

const addLine = (text: string, line: string): string =>
  text.trim() === '' ? line : `${text}\n\n${line}`

const readStep = (call: acp.ToolCall): Step => ({
  line: [call.title.replaceAll('_', ' '), call.content[0] ?? ''].filter(Boolean).join(' '),
  path: call.locations[0]?.path ?? '',
})

function addText(state: TaskState, { messageId, text }: acp.MessageChunk): void {
  const isNextMessage = messageId !== state.messageId && state.text.trim() !== ''
  state.text = isNextMessage ? addLine(state.text.trimEnd(), text) : state.text + text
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

/** How a task ended: its text or why it failed, and the last change it made, which stays when the task failed. */
interface TaskOutcome {
  readonly answered: Result<string, ConnectionCallFailure>
  readonly change: Pick<Reply, 'action' | 'path' | 'run'> | undefined
}

async function runTask(
  client: ConnectionCallClient,
  request: acp.TaskRequest,
  model: AgentModel,
  show: (live: LiveTurn) => void,
): Promise<TaskOutcome> {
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
  const state: TaskState = { text: '', messageId: '', step: '', done: null, started: new Map() }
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
      const run = request.toolContext[RUN_CONTEXT] ?? ''
      const change = done ? { action: done.line, path: done.path, run } : undefined
      if (!next.value.ok) return { answered: asFailure(next.value.error), change }
      const { stopReason } = fromBinary(acp.TaskDoneSchema, next.value.value)
      const limit = LIMIT_WORDS.get(stopReason)
      return { answered: asValue(limit ? addLine(text, limit) : text), change }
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
        const { answered, change } = await runTask(client, request, question.model, show)
        if (answered.ok) return asValue({ text: answered.value, ...change })
        const line = await getFailureLine(answered.error, readLimitLine)
        return change ? asValue({ text: line, ...change }) : asFailure(line)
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
