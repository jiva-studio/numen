import { UnsavedBuffersError } from '@numen/plugin-sdk'
import { markUnreachable, type BufferTab } from './bufferTab'
import type { createBufferReader } from './bufferReader'
import { RETRYABLE_ERRORS, type createBufferWriter } from './bufferWriter'

/** A tab whose text an error stopped from being written. */
const isUnsavedTab = (tab: BufferTab): boolean =>
  tab.state === 'error' && tab.baseline !== null && tab.body !== tab.baseline.prose

/** Writes every tab at once, and gives the person the choice between the text and the file for each tab that stays unwritten. */
export function createBufferFlush(
  tabs: ReadonlyMap<string, BufferTab>,
  writer: ReturnType<typeof createBufferWriter>,
  reader: ReturnType<typeof createBufferReader>,
) {
  /** Writes the text over the file, and answers once the write has ended. */
  async function keep(id: string): Promise<void> {
    const tab = tabs.get(id)
    if (!tab) return
    tab.keepOverride = true
    tab.state = 'unsaved'
    await writer.write(id).catch(() => markUnreachable(tab))
  }

  /** Writes every tab, trying again those a retryable error stopped, and rejects if text stays unwritten. */
  async function flush(): Promise<void> {
    for (const tab of tabs.values()) {
      if (isUnsavedTab(tab) && tab.error !== null && RETRYABLE_ERRORS.includes(tab.error)) {
        tab.state = 'unsaved'
        tab.error = null
      }
    }
    await Promise.all(
      Array.from(tabs.keys()).map((id) =>
        writer.write(id).catch(() => markUnreachable(tabs.get(id))),
      ),
    )
    const unsavedTabs = Array.from(tabs.values()).filter(isUnsavedTab)
    if (unsavedTabs.length > 0) {
      throw new UnsavedBuffersError(
        unsavedTabs.map((tab) => ({
          name: tab.path,
          keep: () => keep(tab.id),
          take: () => reader.take(tab),
        })),
      )
    }
  }

  return { flush, keep }
}
