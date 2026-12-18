/**
 * The agent the core runs: a message goes to the operation acp.task of the shell through the connection calls of the
 * core, and the models it answers with are the options of the row of the agent.
 */
import { create, fromBinary, toBinary } from '@bufbuild/protobuf'
import {
  createConnectionCallClient,
  type ConnectionCallClient,
  type ConnectionCallFailure,
} from '@numen/core-client'
import { acp } from '@numen/plugin-sdk/contracts'
import { asFailure, asValue, type Result } from '@numen/result'
import { formatError } from '@/shared/api/errors'
import type { MobileClients } from '@/shared/api/clients'
import type { Agent, AgentModel, LiveTurn, Reply } from '../lib/chat'
import { WORDS } from '../words'

/** The rows of the shell answer the operation; the core uses the connections it detected. */
const SHELL = 'app'

/** The row field whose values are the models of the agent. */
const MODELS = 'llm.models'

/** The kinds of a tool call that change the vault: the thing the agent did. */
const CHANGES: readonly acp.ToolKind[] = [acp.ToolKind.EDIT, acp.ToolKind.DELETE, acp.ToolKind.MOVE]

/** What one tool call says: the step line and the note it works on. */
interface Step {
  readonly line: string
  readonly path: string
}

/** The reply so far: its text, the step running now, and the changes the agent started and those it completed. */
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

// A change counts as done only once its call completed: a call that failed changed nothing.
function readFrame(frame: acp.TaskFrame, state: TaskState): void {
  const { update } = frame
  if (update.case === 'agentMessageChunk') {
    state.text += update.value.text
    state.step = ''
  } else if (update.case === 'toolCall') {
    const step = readStep(update.value)
    state.step = step.line
    if (CHANGES.includes(update.value.kind)) state.started.set(update.value.toolCallId, step)
  } else if (update.case === 'toolCallUpdate') {
    const step = state.started.get(update.value.toolCallId)
    if (step && update.value.status === acp.ToolCallStatus.COMPLETED) state.done = step
    if (
      update.value.status === acp.ToolCallStatus.COMPLETED ||
      update.value.status === acp.ToolCallStatus.FAILED
    )
      state.started.delete(update.value.toolCallId)
  }
}

function getFailureLine(failure: ConnectionCallFailure): string {
  if (failure.error === 'noConnection') return WORDS.noConnection
  switch (failure.failures.at(-1)?.code) {
    case 'rateLimited':
      return WORDS.limitReached
    case 'rejectedKey':
    case 'paymentRequired':
      return WORDS.notSignedIn
    case 'unavailable':
      return WORDS.notStarted
    default:
      return failure.message || WORDS.notStarted
  }
}

async function runTask(
  client: ConnectionCallClient,
  request: acp.TaskRequest,
  model: AgentModel | null,
  show: (live: LiveTurn) => void,
): Promise<Result<Reply, string>> {
  const frames = client.call(
    {
      pluginId: SHELL,
      operation: acp.OPERATION_TASK,
      payload: toBinary(acp.TaskRequestSchema, request),
    },
    {
      priority: 'interactive',
      ...(model
        ? { preferred: { connectionId: model.connectionId, options: { model: model.value } } }
        : {}),
    },
  )
  const state: TaskState = { text: '', step: '', done: null, started: new Map() }
  for (;;) {
    const next = await frames.next()
    const { text, done } = state
    if (next.done === true) {
      show({ step: '', text, isRunning: false })
      if (!next.value.ok) return asFailure(getFailureLine(next.value.error))
      return asValue(done ? { text, action: done.line, path: done.path } : { text })
    }
    readFrame(fromBinary(acp.TaskFrameSchema, next.value), state)
    show({ step: state.step, text: state.text, isRunning: true })
  }
}

/** The agent over the connection calls of the core. */
export function createAgentApi(rpc: MobileClients['connectionCalls']): Agent {
  const client = createConnectionCallClient(rpc)
  return {
    ask: async (question, show) => {
      const request = create(acp.TaskRequestSchema, {
        prompt: question.text,
        conversation: question.chatId,
        vaultId: question.vaultId,
      })
      try {
        return await runTask(client, request, question.model, show)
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
