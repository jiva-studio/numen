/**
 * What the panel shows: the transcript, what the agent is doing, and whether an
 * answer is still on its way, in the panel's vocabulary and not the agent's.
 *
 * An answer grows as its pieces arrive. Each tool call is a line of its own, put up the moment the
 * call is made and kept in order with the answers around it, with the wait after them.
 * Every question carries the name of the conversation, and the provider answers
 * them all in one session while it keeps it.
 */
import { computed, ref, shallowRef, type Ref } from 'vue'
import { onNextFrame, type Paint } from '@numen/ui'
import type {
  ConnectionError,
  ConnectionHost,
  ConnectionPreferredRow,
  Result,
} from '@numen/plugin-sdk'
import { acp, type chathistory } from '@numen/plugin-sdk/contracts'
import { createAnswer, type Answer } from './answer'
import type { ChatRun } from './chatRun'
import { createWorkLine, type WorkLine } from './work'
import { createPlanTurn, readFrames } from './frames'
import { listEarlierMessages } from '../lib/earlier'
import { getErrorText, t } from '../../lib/t'
import type { Turn } from '../../types'

/** The key of the tool context that names the run of one question, which the core records the writes under. */
const RUN_CONTEXT = 'app/run'
const CHAT_CONTEXT = 'app/chatId'

/** getSourcePath returns the file the line of a turn works on, null where it works on none. */
export interface Conversation {
  readonly turns: Ref<Turn[]>
  readonly isAnswerPending: Readonly<Ref<boolean>>
  readonly ask: (question: string) => Promise<void>
  readonly getSourcePath: (turn: string) => string | null
  readonly stop: () => void
}

/**
 * toolContext is handed to every tool the agent calls; vault is the vault the tools work on, empty for the
 * vault the window shows. getPreferredRow returns the row each question asks first, undefined for the rows
 * in their order. reserve returns no run for a question that is not saved.
 */
export interface ConversationOptions {
  readonly connections: ConnectionHost
  readonly conversation: string
  readonly toolContext?: Readonly<Record<string, string>> | undefined
  readonly vault?: string | undefined
  readonly paint?: Paint | undefined
  readonly getPreferredRow?: (() => ConnectionPreferredRow | undefined) | undefined
  readonly reserve?: (
    question: string,
  ) => Promise<Result<ChatRun | undefined, chathistory.HistoryError>>
}

/**
 * A failure the answer already ends with marks the answer failed; any other failure goes on a turn of its
 * own. A call's line settles when the call ends, and the wait shows again once no call is running; it shows again too
 * while the model reasons. A call still being written says how many characters of its text have arrived.
 */
export function useConversation(options: ConversationOptions): Conversation {
  const transcript = useConversationTurns()
  const { turns, paths, put, drop, nextId } = transcript
  const { isAnswerPending, startFlight, stop, endFlight } = useFlightState(
    options.reserve !== undefined,
  )

  const ask = async (question: string) => {
    if (!question || isAnswerPending.value) return
    const promptId = options.reserve ? undefined : nextId()
    const work = createWorkLine({ put, drop, paths, createId: nextId }, nextId())
    const flight = startFlight(work.clear)
    const preferred = readPreferredRow(options.getPreferredRow)
    const spoken = listEarlierMessages(turns.value)
    try {
      const run = await reserveRun(options, question)
      const prompt: Turn = {
        id: run?.questionId ?? promptId ?? nextId(),
        voice: 'prompt',
        text: question,
      }
      put({ ...prompt, isUnanswered: true })
      work.setWaiting(true)
      const earlier = run?.earlier ?? spoken
      const request = { question, earlier, flight, work, preferred, run }
      if (await sendQuestion(options, transcript, request)) put(prompt)
    } finally {
      endFlight(flight)
    }
  }

  return {
    turns,
    isAnswerPending,
    ask,
    getSourcePath: (turn: string) => paths.get(turn) ?? null,
    stop,
  }
}

async function reserveRun(
  options: ConversationOptions,
  question: string,
): Promise<ChatRun | undefined> {
  if (!options.reserve) return undefined
  const reserved = await options.reserve(question)
  if (!reserved.ok) throw new Error(getErrorText(reserved.error))
  return reserved.value
}

interface QuestionRequest {
  readonly question: string
  readonly earlier: readonly acp.EarlierMessage[]
  readonly flight: AbortController
  readonly work: WorkLine
  readonly preferred: { preferred?: ConnectionPreferredRow }
  readonly run: ChatRun | undefined
}

function getTaskFrames(options: ConversationOptions, request: QuestionRequest) {
  const { question, earlier, flight, preferred, run } = request
  return acp.runTask(
    options.connections,
    {
      prompt: question,
      conversation: run?.chatId ?? options.conversation,
      toolContext: {
        ...options.toolContext,
        ...(run ? { [CHAT_CONTEXT]: run.chatId } : {}),
        [RUN_CONTEXT]: run?.runId ?? crypto.randomUUID(),
      },
      vaultId: options.vault ?? '',
      history: [...earlier],
      ...(run ? { savedTurn: { parentId: run.parentId, answerId: run.answerId } } : {}),
    },
    { signal: flight.signal, priority: 'interactive', ...preferred },
  )
}

function isCanceled(end: Result<acp.TaskDone, ConnectionError> | null) {
  if (!end) return false
  return end.ok ? end.value.stopReason === acp.StopReason.CANCELED : end.error.error === 'canceled'
}

function getOutcome(isStopped: boolean, failure: string): chathistory.TurnOutcome {
  if (isStopped) return 'stopped'
  return failure ? 'failed' : 'completed'
}

const isAnswered = (outcome: chathistory.TurnOutcome, answer: Answer): boolean =>
  outcome === 'completed' && answer.hasContent()

async function finishRun(
  run: ChatRun | undefined,
  outcome: chathistory.TurnOutcome,
  failure: string,
  transcript: ReturnType<typeof useConversationTurns>,
) {
  if (!run) return
  const result = await run.finish(outcome, outcome === 'failed' ? failure : '')
  if (!result.ok) {
    transcript.put({
      id: transcript.nextId(),
      voice: 'response',
      text: getErrorText(result.error),
      state: 'failed',
    })
  }
}

async function sendQuestion(
  options: ConversationOptions,
  transcript: ReturnType<typeof useConversationTurns>,
  request: QuestionRequest,
): Promise<boolean> {
  const { put, drop, nextId } = transcript
  const { flight, work, run } = request
  let answerId = run?.answerId
  const createId = () => {
    const id = answerId ?? nextId()
    answerId = undefined
    return id
  }
  const answer = createAnswer({ put, drop, createId }, options.paint ?? onNextFrame)
  const plan = createPlanTurn(put, nextId)
  let failure = ''
  let isStopped = false
  let outcome: chathistory.TurnOutcome
  try {
    if (flight.signal.aborted) return false
    const frames = getTaskFrames(options, request)
    const end = await readFrames(frames, flight.signal, { answer, work, plan, run })
    isStopped = isCanceled(end)
    work.clear()
    plan.settle()
    if (end && !flight.signal.aborted) {
      failure = settleTurn({ answer, end }, put, createId)
    } else answer.settle()
  } catch {
    work.clear()
    plan.settle()
    answer.settle()
    if (!flight.signal.aborted) {
      failure = t('chat.unreachable')
      put({
        id: createId(),
        voice: 'response',
        get text() {
          return t('chat.unreachable')
        },
        state: 'failed',
      })
    }
  } finally {
    outcome = getOutcome(flight.signal.aborted || isStopped, failure)
    await finishRun(run, outcome, failure, transcript)
  }
  return isAnswered(outcome, answer)
}

const readPreferredRow = (
  getPreferredRow: (() => ConnectionPreferredRow | undefined) | undefined,
): { preferred?: ConnectionPreferredRow } => {
  const preferred = getPreferredRow?.()
  return preferred ? { preferred } : {}
}

interface SettleTurnOptions {
  readonly answer: Answer
  readonly end: Result<acp.TaskDone, ConnectionError>
}

const getStopKey = (reason: acp.StopReason) => {
  switch (reason) {
    case acp.StopReason.MAX_TOKENS:
      return 'chat.maxTokens'
    case acp.StopReason.MAX_TURN_REQUESTS:
      return 'chat.maxTurnRequests'
    case acp.StopReason.REFUSAL:
      return 'chat.refusal'
    default:
      return undefined
  }
}

function describeFailure({ code, connectionName }: ConnectionError['failures'][number]): string {
  switch (code) {
    case 'modelDownloading':
    case 'modelDownloadFailed':
    case 'modelDownloadNetwork':
    case 'modelDownloadStorage':
    case 'modelDownloadNoSpace':
      return t('chat.failed.unavailable', { name: connectionName })
    default:
      return t(`chat.failed.${code}`, { name: connectionName })
  }
}

const describeFailures = ({ failures }: ConnectionError): string =>
  failures.length === 0 ? t('chat.unreachable') : failures.map(describeFailure).join('; ')

function putFailure(
  answer: Answer,
  error: ConnectionError,
  put: (turn: Turn) => void,
  nextId: () => string,
) {
  const text = answer.getText().trim()
  if (answer.hasContent() && text.endsWith(describeFailures(error))) {
    answer.fail()
    return
  }
  answer.settle()
  put({
    id: nextId(),
    voice: 'response',
    get text() {
      return describeFailures(error)
    },
    state: 'failed',
  })
}

function settleTurn(options: SettleTurnOptions, put: (turn: Turn) => void, nextId: () => string) {
  const { answer, end } = options
  if (!end.ok) {
    if (end.error.error === 'canceled') {
      answer.settle()
      return ''
    }
    if (end.error.error === 'noConnection') {
      answer.settle()
      put({
        id: nextId(),
        voice: 'response',
        get text() {
          return t('composer.noAgentMessage')
        },
        state: 'failed',
        offersSettings: true,
      })
      return t('composer.noAgentMessage')
    }
    putFailure(answer, end.error, put, nextId)
    return describeFailures(end.error)
  }

  const reason = end.value.stopReason
  const stopKey = getStopKey(reason)
  const hasContent = answer.hasContent()
  answer.settle()
  if (stopKey) {
    put({
      id: nextId(),
      voice: 'response',
      get text() {
        return t(stopKey)
      },
      state: 'failed',
    })
    return t(stopKey)
  }
  if (!hasContent && reason !== acp.StopReason.CANCELED) {
    put({
      id: nextId(),
      voice: 'response',
      get text() {
        return t('chat.noAnswer')
      },
    })
  }
  return ''
}

function useConversationTurns() {
  const turns = ref<Turn[]>([])
  const paths = new Map<string, string>()
  let next = 0

  const saveTurn = (turn: Turn) => {
    const index = turns.value.findIndex((other) => other.id === turn.id)
    if (index < 0) turns.value.push(turn)
    else turns.value[index] = turn
  }

  const drop = (id: string) => {
    paths.delete(id)
    turns.value = turns.value.filter((turn) => turn.id !== id)
  }

  const createId = () => {
    while (turns.value.some((turn) => turn.id === `${next}`)) {
      next += 1
    }
    return `${next++}`
  }

  return { turns, paths, put: saveTurn, drop, nextId: createId }
}

/** The answer in progress: what aborts it and what clears its work line. */
interface Flight {
  readonly controller: AbortController
  readonly clear: () => void
}

function useFlightState(hasHistory: boolean) {
  const flight = shallowRef<Flight | null>(null)
  const isAnswerPending = computed(() => flight.value !== null)

  const startFlight = (clear: () => void): AbortController => {
    const controller = new AbortController()
    flight.value = { controller, clear }
    return controller
  }

  const stop = () => {
    const current = flight.value
    if (!current) return
    if (!hasHistory) flight.value = null
    current.controller.abort()
    current.clear()
  }

  const endFlight = (controller: AbortController) => {
    if (flight.value?.controller === controller) flight.value = null
  }

  return { isAnswerPending, startFlight, stop, endFlight }
}
