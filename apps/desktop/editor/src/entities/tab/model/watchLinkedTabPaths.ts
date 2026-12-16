/**
 * Every linked tab of a window leads its group: when the path a tab shows changes, the tabs
 * linked to it follow.
 */
import { watch, type WatchStopHandle } from 'vue'
import type { TabId, TabLinkGroup } from '../lib/links'
import type { WindowTabs } from './windowTabs'

/** What the watch reads: the tabs of the window, their links, and the sync it hands a new path to. */
export interface LinkedTabPathsDeps {
  readonly windowTabs: Pick<WindowTabs, 'tabs'>
  readonly tabLinks: { readonly groups: ReadonlyMap<string, TabLinkGroup> }
  readonly tabSync: { syncOpenPath(tabId: TabId, path: string, title: string): void }
}

interface ShownPath {
  readonly path: string
  readonly title: string
}

/** The path and the title each linked tab of this window shows, by tab. */
function readLinkedTabPaths(deps: LinkedTabPathsDeps): ReadonlyMap<TabId, ShownPath> {
  const shown = new Map<TabId, ShownPath>()
  for (const group of deps.tabLinks.groups.values()) {
    for (const tabId of group.tabs) {
      const tab = deps.windowTabs.tabs.getTab(tabId)
      const path = tab?.kind.address?.getOpenTab?.(tab.state).path
      if (!tab || !path) continue
      shown.set(tabId, { path, title: tab.kind.getTitle?.(tab.state) ?? '' })
    }
  }
  return shown
}

/**
 * Syncs the new path of each linked tab of the window that changed the path it shows. A tab
 * that was not linked, or showed no path, before the change syncs nothing.
 */
export function watchLinkedTabPaths(deps: LinkedTabPathsDeps): WatchStopHandle {
  return watch(
    () => readLinkedTabPaths(deps),
    (shown, before) => {
      for (const [tabId, { path, title }] of shown) {
        const previous = before.get(tabId)
        if (previous && previous.path !== path) deps.tabSync.syncOpenPath(tabId, path, title)
      }
    },
  )
}
