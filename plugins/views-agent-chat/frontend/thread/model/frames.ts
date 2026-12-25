import type { ConnectionError, Result } from '@numen/plugin-sdk'
import { acp } from '@numen/plugin-sdk/contracts'
import type { PlanItem, PlanStatus, Turn } from '../../types'
import type { Answer } from './answer'
import type { ChatRun } from './chatRun'
import type { WorkLine } from './work'

const PLAN_STATUSES: Readonly<Record<acp.PlanEntryStatus, PlanStatus>> = {
  [acp.PlanEntryStatus.UNSPECIFIED]: 'pending',
  [acp.PlanEntryStatus.PENDING]: 'pending',
  [acp.PlanEntryStatus.IN_PROGRESS]: 'active',
  [acp.PlanEntryStatus.COMPLETED]: 'done',
}

/** The plan of one exchange: one turn, put up with the first plan and replaced by each next one. */
interface PlanTurn {
  readonly show: (entries: readonly acp.PlanEntry[]) => void
  readonly settle: () => void
}

export function createPlanTurn(put: (turn: Turn) => void, nextId: () => string): PlanTurn {
  let id = ''
  let items: readonly PlanItem[] = []
  const draw = (state: 'arriving' | 'settled') =>
    put({ id, voice: 'plan', text: '', plan: items, state })
  return {
    show: (entries) => {
      if (!id) id = nextId()
      items = entries.map((entry) => ({
        text: entry.content,
        status: PLAN_STATUSES[entry.status],
      }))
      draw('arriving')
    },
    settle: () => {
      if (id) draw('settled')
    },
  }
}

interface FrameContext {
  readonly run: ChatRun | undefined
  readonly answer: Answer
  readonly work: WorkLine
  readonly plan: PlanTurn
  readonly calls: Set<string>
}

const isEnded = (status: acp.ToolCallStatus | undefined): boolean =>
  status === acp.ToolCallStatus.COMPLETED || status === acp.ToolCallStatus.FAILED

function endCall(id: string, context: FrameContext): void {
  context.calls.delete(id)
  context.work.end(id)
  if (context.calls.size > 0) return
  context.work.setWaiting(true)
}

function endCalls(context: FrameContext): void {
  for (const id of context.calls) context.work.end(id)
  context.calls.clear()
}

function applyMessageChunk(text: string, context: FrameContext): void {
  if (text === '') return
  const { answer, work } = context
  endCalls(context)
  work.setWaiting(false)
  answer.say(text)
  context.run?.append(text)
}

function applyThought(context: FrameContext): void {
  const { answer, work } = context
  endCalls(context)
  answer.settle()
  work.setWaiting(true)
}

function applyToolCallUpdate(change: acp.ToolCallUpdate, context: FrameContext): void {
  if (isEnded(change.status)) {
    endCall(change.toolCallId, context)
    return
  }
  const written = change.diffs.reduce((count, diff) => count + [...diff.newText].length, 0)
  if (written > 0 && context.calls.has(change.toolCallId))
    context.work.write(change.toolCallId, written)
}

function applyToolCall(call: acp.ToolCall, context: FrameContext): void {
  const { answer, work, calls } = context
  answer.settle()
  work.setWaiting(false)
  calls.add(call.toolCallId)
  work.reach(call.toolCallId, {
    title: call.title,
    subject: call.content[0] ?? '',
    path: call.locations[0]?.path ?? '',
  })
  if (isEnded(call.status)) endCall(call.toolCallId, context)
}

function applyFrame(frame: acp.TaskFrame, context: FrameContext): void {
  const { update } = frame
  switch (update.case) {
    case 'agentMessageChunk':
      applyMessageChunk(update.value.text, context)
      break
    case 'plan':
      context.work.setWaiting(false)
      context.plan.show(update.value.entries)
      break
    case 'toolCall':
      applyToolCall(update.value, context)
      break
    case 'toolCallUpdate':
      applyToolCallUpdate(update.value, context)
      break
    case 'agentThoughtChunk':
      applyThought(context)
      break
    default:
      break
  }
}

interface FrameRunner {
  readonly run: ChatRun | undefined
  readonly answer: Answer
  readonly work: WorkLine
  readonly plan: PlanTurn
}

export async function readFrames(
  frames: AsyncGenerator<acp.TaskFrame, Result<acp.TaskDone, ConnectionError>>,
  signal: AbortSignal,
  runner: FrameRunner,
): Promise<Result<acp.TaskDone, ConnectionError> | null> {
  const context: FrameContext = { ...runner, calls: new Set() }
  for (;;) {
    const next = await frames.next()
    if (signal.aborted) return null
    if (next.done === true) return next.value
    applyFrame(next.value, context)
  }
}
