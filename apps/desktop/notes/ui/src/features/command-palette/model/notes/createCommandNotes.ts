import type { Notes } from '@/shared/model/command'
import type { StoredNotes } from '../../types'
import type { WindowTabs } from '@/entities/tab'

type TabsOfWindow = Pick<WindowTabs, 'tabs' | 'panes'>

type OpenTab = NonNullable<ReturnType<TabsOfWindow['tabs']['getTab']>>

function isAtPath(windowTab: OpenTab, path: string): boolean {
  const openPath = windowTab.kind.address?.getOpenTab?.(windowTab.state).path
  if (openPath === path) return true
  const target = windowTab.kind.address?.getTarget?.(windowTab.state)
  return target?.file === path || target?.path === path
}

function isTabAtPath(windowTab: ReturnType<TabsOfWindow['tabs']['getTab']>, path: string): boolean {
  if (!windowTab) return false
  // A tool such as the plex follows the note in front; the tab that holds the file is another.
  return !windowTab.kind.display?.isTool && isAtPath(windowTab, path)
}

function findActiveTabAt(windowTabs: TabsOfWindow, path: string): string | null {
  if (!path) return null
  for (const tab of windowTabs.tabs.tabs.value) {
    if (isTabAtPath(windowTabs.tabs.getTab(tab.id), path)) return tab.id
  }
  return null
}

/**
 * The open files a command can access: those held by the note editors, and those
 * a tab kind serves.
 */
export function createCommandNotes(reached: StoredNotes, windowTabs: TabsOfWindow): Notes {
  const getTab = (id: string) => windowTabs.tabs.getTab(id)
  return {
    openFile: (path, title, placement, place) => reached.openFile(path, title, placement, place),
    getTabAt: (path: string) => {
      const id = reached.getTabAt(path)
      if (id && getTab(id)) return id
      return findActiveTabAt(windowTabs, path) ?? id
    },
    getPath: (id: string) => {
      const path = reached.getPath(id)
      if (path !== id) return path
      const tab = getTab(id)
      return tab?.kind.address?.getOpenTab?.(tab.state).path ?? id
    },
    isAsking: (id: string) => {
      const tab = getTab(id)
      return tab?.kind.events?.isAsking?.(tab.state) ?? false
    },
    flushPending: async (id: string) => {
      await reached.flushPending(id)
      const tab = getTab(id)
      await tab?.kind.events?.flushPending?.(tab.state)
    },
    close: (id: string, path?: string) => {
      for (const tab of windowTabs.tabs.tabs.value) {
        if (path ? !isTabAtPath(getTab(tab.id), path) : tab.id !== id) continue
        reached.close(tab.id)
        windowTabs.panes.discardTab(tab.id)
      }
    },
  }
}
