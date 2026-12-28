import { isDirty, isHoldingText, type BufferTab } from './bufferTab'
import { RETRYABLE_ERRORS, type createBufferWriter } from './bufferWriter'

const isUnwritten = (tab: BufferTab): boolean => tab.state === 'unsaved' || tab.state === 'saving'

const isFailedWithText = (tab: BufferTab): boolean =>
  tab.state === 'error' &&
  isDirty(tab) &&
  tab.error !== null &&
  RETRYABLE_ERRORS.includes(tab.error)

/** Closes the tabs: the text of a tab is written first, and a tab whose text could not be written stays open. */
export function createBufferClose(
  tabs: Map<string, BufferTab>,
  writer: ReturnType<typeof createBufferWriter>,
) {
  const closing = new Map<string, Promise<boolean>>()

  function discard(id: string): void {
    writer.clear(id)
    tabs.delete(id)
  }

  /** Releases a tab with no write under way. After a failed write, a tab refuses one close and the next one releases it. */
  function release(tab: BufferTab): boolean {
    if (isHoldingText(tab)) return false
    if (isFailedWithText(tab) && !tab.hasRefusedClose) {
      tab.hasRefusedClose = true
      return false
    }
    discard(tab.id)
    return true
  }

  /** Writes until no edit is left, including the edits made during a write. */
  async function writeAndRelease(tab: BufferTab): Promise<boolean> {
    await writer.write(tab.id)
    if (tabs.get(tab.id) !== tab) return true
    return isUnwritten(tab) ? writeAndRelease(tab) : release(tab)
  }

  /** Closes a tab and returns whether it closed. A second call during a close returns the result of the first one. */
  async function close(id: string): Promise<boolean> {
    const running = closing.get(id)
    if (running) return running
    const tab = tabs.get(id)
    if (!tab) return true
    if (!isUnwritten(tab)) return release(tab)
    const closed = writeAndRelease(tab).finally(() => closing.delete(id))
    closing.set(id, closed)
    return closed
  }

  return { close, discard }
}
