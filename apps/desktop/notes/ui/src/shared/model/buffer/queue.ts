/**
 * Save timer, flush coordination, and read/write execution of one open file.
 */
import type { Result } from '@numen/result'
import type { BufferEditor, FileText } from '@numen/plugin-host'
import type { Effect, Event, ReadResult, WriteResult } from './tab'

export interface BufferQueueDeps {
  readonly editor: Pick<BufferEditor, 'read' | 'write' | 'isSameText'>
  readonly isOpen: () => boolean
  readonly dispatch: (event: Event) => void
  readonly resumeClosing: () => void
}

type WriteRequest = Omit<Extract<Effect, { kind: 'write' }>, 'kind'>

function toReadResult(reply: Result<FileText, string>): ReadResult {
  if (reply.ok) return { kind: 'body', body: reply.value.text, at: reply.value.at }
  if (reply.error === 'notFound') return { kind: 'missing' }
  return { kind: 'error', error: reply.error }
}

function toWriteResult(reply: Result<string, string>, path: string): WriteResult {
  if (reply.ok) return { kind: 'ok', at: reply.value }
  if (reply.error === 'notFound') return { kind: 'missing', path }
  return { kind: 'error', error: reply.error }
}

function createSaveTimer(dispatch: BufferQueueDeps['dispatch']) {
  let timer: ReturnType<typeof setTimeout> | undefined

  const cancelTimer = (): void => clearTimeout(timer)

  const startTimer = (after: number): void => {
    cancelTimer()
    timer = setTimeout(() => dispatch({ kind: 'timerFired' }), after)
  }

  return { startTimer, cancelTimer }
}

export function createBufferQueue(deps: BufferQueueDeps) {
  const { editor, isOpen, dispatch, resumeClosing } = deps
  const { startTimer, cancelTimer } = createSaveTimer(dispatch)
  let flushWaiters: (() => void)[] = []

  const resolveFlush = (): void => {
    const waiting = flushWaiters
    // Stryker disable next-line ArrayDeclaration: a stale waiter is a resolved promise callback, and calling it again changes nothing
    flushWaiters = []
    for (const isDone of waiting) isDone()
  }

  const flushPending = (): Promise<void> =>
    new Promise((isDone) => {
      if (!isOpen()) return isDone()
      flushWaiters.push(isDone)
      dispatch({ kind: 'flush' })
    })

  const read = async (path: string, generation: number): Promise<void> => {
    let answer: ReadResult
    try {
      answer = toReadResult(await editor.read(path))
    } catch {
      answer = { kind: 'error', error: 'unreachable' }
    }
    dispatch({ kind: 'read', generation, answer })
  }

  const checkUnansweredText = async (request: WriteRequest): Promise<FileText | null> => {
    const { path, baseline, unansweredText } = request
    if (unansweredText === null) return baseline
    const answer = await editor.read(path)
    const foundText =
      answer.ok && editor.isSameText(answer.value.text, unansweredText) ? answer.value : null
    dispatch({ kind: 'checked', written: foundText })
    return foundText ?? baseline
  }

  const send = async (request: WriteRequest): Promise<WriteResult> => {
    const { path, body } = request
    let baseline: FileText | null
    try {
      baseline = await checkUnansweredText(request)
    } catch {
      return { kind: 'error', error: 'unreachable' }
    }
    try {
      return toWriteResult(await editor.write(path, body, baseline), path)
    } catch {
      return { kind: 'unanswered' }
    }
  }

  const write = async (request: WriteRequest): Promise<void> => {
    dispatch({ kind: 'written', answer: await send(request) })
    resumeClosing()
  }

  const discard = (): void => {
    cancelTimer()
    resolveFlush()
  }

  return { startTimer, cancelTimer, resolveFlush, flushPending, read, write, discard }
}
