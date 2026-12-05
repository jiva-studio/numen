import { createRequestGuard } from '@numen/ui'
import type { Result } from '@numen/result'
import { formatError } from '@/shared/api/errors'
import { clearMessage, type MessageWriter } from '@/shared/model/notices/messages'

/** The words of a store whose data the core holds. */
export interface RemoteWords<Failure> {
  readonly loadFailed: string
  readonly describeFailure: (failure: Failure) => string
}

/**
 * What a call does around the answer of the core: `onValue` runs before the value is answered, `onFailure` before
 * the failure is answered, with the failure as the core gave it, and `describe` words the failure where the words of
 * the store do not.
 */

export interface RunSteps<Value, Failure> {
  readonly onValue?: (value: Value) => void | Promise<void>
  readonly onFailure?: (failure: Failure) => void | Promise<void>
  readonly describe?: (failure: Failure) => string
}

/**
 * The reads and calls of a store: a read writes its failure as a message and a successful one clears the
 * message, and the answer of a read started before another is dropped. A call answers a value, or the
 * words of its refusal or its fault.
 */
export function createRemoteCalls<Failure>(words: RemoteWords<Failure>, notify: MessageWriter) {
  const guard = createRequestGuard()

  /** Applies what `read` answers and answers it, or answers nothing where the read failed or was dropped. */
  const load = async <Value>(
    read: () => Promise<Value>,
    apply: (value: Value) => void,
  ): Promise<Value | undefined> => {
    const mine = guard.acquireRequest()
    try {
      const value = await read()
      if (!mine.isCurrent) return undefined
      apply(value)
      clearMessage(notify)
      return value
    } catch (caughtError) {
      if (mine.isCurrent) notify(`${words.loadFailed} ${formatError(caughtError)}`, 'error')
      return undefined
    }
  }

  const run = async <Value>(
    operation: () => Promise<Result<Value, Failure>>,
    steps: RunSteps<Value, Failure> = {},
  ): Promise<Result<Value, string>> => {
    try {
      const answer = await operation()
      if (!answer.ok) {
        await steps.onFailure?.(answer.error)
        return { ok: false, error: (steps.describe ?? words.describeFailure)(answer.error) }
      }
      await steps.onValue?.(answer.value)
      return { ok: true, value: answer.value }
    } catch (caughtError) {
      return { ok: false, error: formatError(caughtError) }
    }
  }

  /** Drops the answers of the reads in flight. */
  const dropReads = (): void => guard.cancel()

  return { load, run, dropReads }
}
