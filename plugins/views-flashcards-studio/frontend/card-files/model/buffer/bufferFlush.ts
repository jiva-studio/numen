import { UnsavedBuffersError } from '@numen/plugin-sdk'
import { isDirty, isHoldingText, markUnreachable, type BufferTab } from './bufferTab'
import type { createBufferReader } from './bufferReader'
import { RETRYABLE_ERRORS, type createBufferWriter } from './bufferWriter'

const isUnsavedTab = (tab: BufferTab): boolean =>
  (tab.state === 'error' && isDirty(tab)) || isHoldingText(tab)

/** Writes every tab at once, and gives the person the choice between the text and the file for each tab that stays unwritten. */
export function createBufferFlush(
  tabs: ReadonlyMap<string, BufferTab>,
  writer: ReturnType<typeof createBufferWriter>,
  reader: ReturnType<typeof createBufferReader>,
) {
  /** Writes the text of a stopped tab, creating a removed file again, and answers once the write has ended. */
  async function keep(id: string): Promise<void> {
    const tab = tabs.get(id)
    if (!tab || tab.baseline === null || (tab.state !== 'gone' && tab.state !== 'error')) return
    if (tab.state === 'gone') tab.shouldCreateFile = true
    tab.state = 'unsaved'
    tab.error = null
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
