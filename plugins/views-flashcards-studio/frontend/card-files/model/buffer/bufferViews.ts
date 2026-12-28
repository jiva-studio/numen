import type { OpenNote } from '../../../lib/buffer/types'
import { isHoldingText, isUnsavedTab, type BufferTab } from './bufferTab'

/** What the open tabs show to the rest of the window. */
export function createBufferViews(tabs: ReadonlyMap<string, BufferTab>) {
  return {
    getOpenIds: (): string[] => Array.from(tabs.keys()),
    getPath: (id: string): string => tabs.get(id)?.path ?? '',
    getFilePath: (id: string): string => tabs.get(id)?.filePath ?? tabs.get(id)?.path ?? '',
    getOpenNote: (id: string): OpenNote => {
      const tab = tabs.get(id)
      if (!tab) {
        return {
          path: '',
          body: '',
          state: 'loading',
          error: null,
          isRead: false,
          hasUnsavedText: false,
        }
      }
      return {
        path: tab.path,
        body: tab.body,
        state: tab.state,
        error: tab.error,
        isRead: tab.baseline !== null,
        hasUnsavedText: isUnsavedTab(tab),
      }
    },
    isHoldingText: (id: string): boolean => {
      const tab = tabs.get(id)
      return tab !== undefined && isHoldingText(tab)
    },
  }
}
