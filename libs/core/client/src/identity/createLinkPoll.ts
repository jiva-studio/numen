/** The reader of one device link. The windows supply their own link projection and display the answers. */
import { asFailure, formatErrorMessage, type Result } from '@numen/result'
import type { LinkInfo } from './identity'

const READ_INTERVAL_MS = 500
const CHANNEL_LIMIT_MS = 15_000
const FAILURE_LIMIT = 6

type Link = Pick<LinkInfo, 'phase'>
type ReadLink<T> = () => Promise<Result<T, string>>

interface LinkPollOptions<T extends Link> {
  read: ReadLink<T>
  cancel: () => Promise<Result<undefined, string>>
  onInfo: (info: T) => void
  onStartError: (error: string) => void
  onStalled: (error?: string) => void
  stallMs?: number | undefined
  wait?: ((ms: number, signal: AbortSignal) => Promise<void>) | undefined
}

function waitForRead(ms: number, signal: AbortSignal): Promise<void> {
  return new Promise((resolve) => {
    const finish = (): void => {
      clearTimeout(timer)
      signal.removeEventListener('abort', finish)
      resolve()
    }
    const timer = setTimeout(finish, ms)
    signal.addEventListener('abort', finish, { once: true })
  })
}

const isEnded = (link: Link): boolean => link.phase === 'linked' || link.phase === 'failed'

async function readLink<T>(read: ReadLink<T>): Promise<Result<T, string>> {
  try {
    return await read()
  } catch (error) {
    return asFailure(formatErrorMessage(error))
  }
}

function createReader<T extends Link>(options: LinkPollOptions<T>, stop: () => Promise<void>) {
  const controller = new AbortController()
  const { signal } = controller
  const isStopped = (): boolean => signal.aborted
  const wait = options.wait ?? waitForRead
  const limit = options.stallMs ?? CHANNEL_LIMIT_MS
  let failures = 0
  let channelWaitMs = 0
  let lastRead = 0
  let lastApplied = 0

  function reportStall(error?: string): void {
    stop().catch(() => undefined)
    options.onStalled(error)
  }

  function apply(answer: Result<T, string>): void {
    if (!answer.ok) {
      failures += 1
      if (failures === FAILURE_LIMIT) reportStall(answer.error)
      return
    }
    failures = 0
    const info = answer.value
    if (isEnded(info)) controller.abort()
    options.onInfo(info)
    channelWaitMs = info.phase === 'waitingForChannel' ? channelWaitMs + READ_INTERVAL_MS : 0
    if (!isStopped() && channelWaitMs >= limit) reportStall()
  }

  async function readOnce(): Promise<void> {
    if (isStopped()) return
    const number = ++lastRead
    const answer = await readLink(options.read)
    if (isStopped() || number < lastApplied) return
    lastApplied = number
    apply(answer)
  }

  async function run(): Promise<void> {
    try {
      while (!isStopped()) {
        await wait(READ_INTERVAL_MS, signal)
        await readOnce()
      }
    } catch (error) {
      if (!isStopped()) reportStall(formatErrorMessage(error))
    }
  }

  return {
    run,
    readOnce,
    finish(): boolean {
      if (isStopped()) return false
      controller.abort()
      return true
    },
  }
}

/** A retry waits for the previous start or cancellation. Only the latest request may publish a link. */
export function createLinkPoll<T extends Link>(options: LinkPollOptions<T>) {
  let reader: ReturnType<typeof createReader<T>> | undefined
  let pending = Promise.resolve()
  let generation = 0

  async function cancel(): Promise<void> {
    await options.cancel()
  }

  function stop(): Promise<void> {
    generation += 1
    const isActive = reader?.finish()
    reader = undefined
    if (!isActive) return pending
    const task = cancel()
    pending = task.catch(() => undefined)
    return task
  }

  async function startLink(request: ReadLink<T>, started: number): Promise<void> {
    const answer = await request()
    if (started !== generation) {
      if (answer.ok && !isEnded(answer.value)) await cancel()
      return
    }
    if (!answer.ok) {
      options.onStartError(answer.error)
      return
    }
    if (!isEnded(answer.value)) {
      reader = createReader(options, stop)
      reader.run().catch(() => undefined)
    }
    options.onInfo(answer.value)
  }

  async function start(request: ReadLink<T>): Promise<void> {
    const previous = stop()
    const started = generation
    await previous
    if (started !== generation) return
    const task = startLink(request, started)
    pending = task.catch(() => undefined)
    await task
  }

  return { start, stop, readOnce: () => reader?.readOnce() }
}
