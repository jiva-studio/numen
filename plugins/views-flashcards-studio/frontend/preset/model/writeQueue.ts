/**
 * Write queuing and dirty-field tracking for preset tabs.
 */
import { sendWrite, type WriteOptions, type WriteQueue } from './presetWrite'

const runWrite = async (queue: WriteQueue, options: WriteOptions): Promise<void> => {
  const { generation } = queue.unsaved
  await sendWrite(queue, options)
  if (generation !== queue.unsaved.generation) return
  queue.inflight.isWriting = false
  const again = queue.inflight.isWriteQueued && !queue.status.hasExternalChange.value
  const next = queue.inflight.queuedOptions ?? options
  queue.inflight.isWriteQueued = false
  queue.inflight.queuedOptions = null
  if (again) {
    await requestWrite(queue, next)
    return
  }
  queue.inflight.activeWrite = null
}

/** Requests a write, queuing behind the active write. */
export const requestWrite = (queue: WriteQueue, options: WriteOptions): Promise<void> => {
  if (queue.inflight.isWriting) {
    queue.inflight.isWriteQueued = true
    queue.inflight.queuedOptions = options
    return queue.inflight.activeWrite ?? Promise.resolve()
  }
  queue.inflight.isWriting = true
  const givenUp = new Promise<void>((resolve) => {
    queue.inflight.endWrite = resolve
  })
  const started = Promise.race([runWrite(queue, options), givenUp])
  queue.inflight.activeWrite = started
  return started
}

/** Flushes any unwritten changes or waits for the active write to finish. */
export const flushWrites = async (queue: WriteQueue, options: WriteOptions): Promise<void> => {
  if (queue.unsaved.dirtyFields.size > 0 && !queue.status.hasExternalChange.value) {
    await requestWrite(queue, options)
    // Stryker disable next-line ConditionalExpression: Settled write is null and awaiting null resolves immediately.
  } else if (queue.inflight.activeWrite) {
    await queue.inflight.activeWrite
  }
}

/** Writes until no edited field is left, and returns whether every field was written. */
export const writeUnsavedSettings = async (
  queue: WriteQueue,
  options: WriteOptions,
): Promise<boolean> => {
  while (queue.unsaved.dirtyFields.size > 0) {
    await flushWrites(queue, options)
    if (queue.status.hasUnsavedSettings.value) return false
  }
  return true
}

/** Gives up the edited fields and the writes under way, which may get no answer. */
export const discardWrites = (queue: WriteQueue): void => {
  queue.unsaved.generation += 1
  queue.unsaved.dirtyFields.clear()
  queue.inflight.endWrite()
  queue.inflight.isWriting = false
  queue.inflight.isWriteQueued = false
  queue.inflight.queuedOptions = null
  queue.inflight.activeWrite = null
  queue.status.hasExternalChange.value = false
  queue.status.hasFailedWrite.value = false
  queue.status.errorMessage.value = ''
}
