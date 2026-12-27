/**
 * Save timers, flush coordination, and read/write execution for open notes.
 */
import type { NoteApi } from '../../api/notes'
import type { NoteResult, WriteResult as CoreWriteResult } from './types'
import type { Event, NoteBaseline, NoteErrorCode, ReadResult, WriteResult } from './tab'

/** The codes a tab holds as its own. */
const TAB_CODES: ReadonlySet<string> = new Set<NoteErrorCode>([
  'tooLarge',
  'bodyUnwritable',
  'notANote',
  'notText',
  'unreadable',
  'unreachable',
  'readOnly',
  'changed',
])

const TAB_CODE_OF: Readonly<Record<string, NoteErrorCode>> = {
  notFound: 'unreadable',
  alreadyExists: 'unreadable',
  invalidName: 'unreadable',
}

/** The code a tab holds for a code a vault answered with, and unreadable for one it has no word for. */
export const convertErrorCode = (from: string): NoteErrorCode =>
  TAB_CODE_OF[from] ?? (TAB_CODES.has(from) ? (from as NoteErrorCode) : 'unreadable')

/** The calls the open notes are read and written through. */
export type NoteBufferApi = Pick<NoteApi, 'readNote' | 'writeNote'>

export interface NoteQueueDeps {
  api: NoteBufferApi
  dispatch: (id: string, event: Event) => void
  hasTab: (id: string) => boolean
  resumeClosing: (id: string) => void
}

export interface NoteWriteRequest {
  path: string
  body: string
  baseline: NoteBaseline | null
  unansweredText: string | null
}

function toReadResult(reply: NoteResult): ReadResult {
  if (reply.ok) {
    return { kind: 'body', body: reply.value.body, at: reply.value.at ?? '' }
  }
  if (reply.error === 'notFound') return { kind: 'missing' }
  return { kind: 'error', error: convertErrorCode(reply.error) }
}

function toWriteResult(reply: CoreWriteResult, path: string): WriteResult {
  if (reply.ok) return { kind: 'ok', at: reply.value.at ?? '' }
  if (reply.error === 'notFound') return { kind: 'missing', path }
  return { kind: 'error', error: convertErrorCode(reply.error) }
}

const endLine = (text: string): string => (text.endsWith('\n') ? text : `${text}\n`)

const isSameText = (one: string, other: string): boolean => endLine(one) === endLine(other)

function createQueueTimers(dispatch: NoteQueueDeps['dispatch']) {
  const timers = new Map<string, ReturnType<typeof setTimeout>>()

  const startTimer = (id: string, after: number): void => {
    clearTimeout(timers.get(id))
    timers.set(
      id,
      setTimeout(() => {
        // Stryker disable next-line CallExpression: clearTimeout on a handle already fired does nothing, so a stale entry is never observed
        timers.delete(id)
        dispatch(id, { kind: 'timerFired' })
      }, after),
    )
  }

  const cancelTimer = (id: string): void => {
    clearTimeout(timers.get(id))
    // Stryker disable next-line CallExpression: clearTimeout on a handle already cleared does nothing, so a stale entry is never observed
    timers.delete(id)
  }

  return { startTimer, cancelTimer }
}

export function createNoteQueue(deps: NoteQueueDeps) {
  const { api, dispatch, hasTab, resumeClosing } = deps
  const { startTimer, cancelTimer } = createQueueTimers(dispatch)
  const flushWaiters = new Map<string, (() => void)[]>()

  const resolveFlush = (id: string): void => {
    const waiting = flushWaiters.get(id) ?? []
    // Stryker disable next-line CallExpression: a stale waiter is a resolved promise callback, and calling it again changes nothing
    flushWaiters.delete(id)
    for (const isDone of waiting) isDone()
  }

  const flushPending = (id: string): Promise<void> =>
    new Promise((isDone) => {
      if (!hasTab(id)) return isDone()
      flushWaiters.set(id, [...(flushWaiters.get(id) ?? []), isDone])
      dispatch(id, { kind: 'flush' })
    })

  const readItem = async (id: string, path: string, generation: number): Promise<void> => {
    let reply: NoteResult
    try {
      reply = await api.readNote(path)
    } catch {
      dispatch(id, { kind: 'read', generation, answer: { kind: 'error', error: 'unreachable' } })
      return
    }
    dispatch(id, { kind: 'read', generation, answer: toReadResult(reply) })
  }

  const checkUnansweredText = async (
    id: string,
    { path, baseline, unansweredText }: NoteWriteRequest,
  ): Promise<NoteBaseline | null> => {
    if (unansweredText === null) return baseline
    const read = await api.readNote(path)
    // The core ends the text it writes with a line break, so the texts are compared with one each.
    const written =
      read.ok && isSameText(read.value.body, unansweredText)
        ? { prose: read.value.body, stat: read.value.at ?? '' }
        : null
    dispatch(id, { kind: 'checked', written })
    return written ?? baseline
  }

  const send = async (id: string, request: NoteWriteRequest): Promise<WriteResult> => {
    const { path, body } = request
    let baseline: NoteBaseline | null
    try {
      baseline = await checkUnansweredText(id, request)
    } catch {
      return { kind: 'error', error: 'unreachable' }
    }
    try {
      return toWriteResult(await api.writeNote(path, body, baseline, true), path)
    } catch {
      return { kind: 'unanswered' }
    }
  }

  const write = async (id: string, request: NoteWriteRequest): Promise<void> => {
    dispatch(id, { kind: 'written', answer: await send(id, request) })
    resumeClosing(id)
  }

  const discard = (id: string): void => {
    cancelTimer(id)
    resolveFlush(id)
  }

  return {
    startTimer,
    cancelTimer,
    resolveFlush,
    flushPending,
    read: readItem,
    write,
    discard,
  }
}
