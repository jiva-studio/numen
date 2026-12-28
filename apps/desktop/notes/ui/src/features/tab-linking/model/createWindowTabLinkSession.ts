/**
 * The session of a window with the tab links of the core: it reports the linkable tabs whenever
 * they change, and cancels and resumes its watch as the page is hidden and shown again.
 */
import { ref, watch } from 'vue'
import { runInBackground, win } from '@numen/ui'
import { formatError } from '@/shared/api/errors'
import { t } from '@/shared/lib/t'
import type { MovedTab, WindowTabs } from '@/entities/tab'
import type { MessageWriter } from '@/shared/model/notices/messages'
import type { TabLinksState } from '../types'
import { createTabLinkSession, getWindowReport, type TabPathApplier } from './tabLinkSession'
import type { TabReports } from './tabReports'
import type { TabLinksApi } from '../api/tab-links'

export interface WindowTabLinkSessionDeps {
  readonly api: Pick<TabLinksApi, 'watchTabLinks' | 'cancelTabLinksWatch'>
  readonly windowId: string
  readonly windowTabs: Pick<WindowTabs, 'tabs' | 'handle'>
  readonly isMain: boolean
  readonly tabLinks: Pick<TabLinksState, 'applySnapshot'>
  readonly reports: Pick<TabReports, 'reportTabs' | 'waitForReports' | 'stop' | 'resume'>
  readonly tabSync: TabPathApplier
  readonly openMovedTab: (moved: MovedTab) => void
  readonly writeMessage: MessageWriter
}

export function createWindowTabLinkSession(deps: WindowTabLinkSessionDeps) {
  const { writeMessage } = deps
  /** Whether another window offers to move a tab into this one. */
  const isHighlighted = ref(false)
  const session = createTabLinkSession({
    ...deps,
    setHighlighted: (isOn) => {
      isHighlighted.value = isOn
    },
    onError: (error) =>
      writeMessage(t('tabs.linksNotWritten', { reason: formatError(error) }), 'error'),
  })
  watch(() => {
    const report = getWindowReport(deps.windowTabs, deps.isMain)
    return JSON.stringify({ tabs: report.tabs, tabCount: report.window.tabCount })
  }, session.reportTabs)
  // Hiding the page cancels the watch in the core; a page restored from the back-forward cache
  // watches again.
  win.addEventListener('pagehide', session.close)
  win.addEventListener('pageshow', (event) => {
    if (!event.persisted) return
    runInBackground(session.reopen(), (error) =>
      writeMessage(t('tabs.linksStopped', { reason: formatError(error) }), 'error'),
    )
  })
  return { isHighlighted, start: session.start, close: session.close }
}
