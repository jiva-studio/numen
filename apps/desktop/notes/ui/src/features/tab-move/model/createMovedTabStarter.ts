import { runInBackground } from '@numen/ui'
import type { MovedTab } from '@/entities/tab'
import { formatError } from '@/shared/api/errors'
import { t } from '@/shared/lib/t'
import type { MessageWriter } from '@/shared/model/notices/messages'
import { createMovedTabOpener, type MovedTabOpenerDeps } from './tabMove'

/** What a tab sent from another window is opened with; the failures are written as messages. */
export interface MovedTabStarterDeps extends Omit<MovedTabOpenerDeps, 'onError'> {
  readonly writeMessage: MessageWriter
}

/** Opens a tab sent from another window without waiting; a failure is written as a message. */
export function createMovedTabStarter(deps: MovedTabStarterDeps): (moved: MovedTab) => void {
  const report = (error: unknown) =>
    deps.writeMessage(t('tabMove.notOpened', { reason: formatError(error) }), 'error')
  const open = createMovedTabOpener({
    windowTabs: deps.windowTabs,
    closeTab: deps.closeTab,
    acceptMove: deps.acceptMove,
    focusWindow: deps.focusWindow,
    ...(deps.wait ? { wait: deps.wait } : {}),
    onError: report,
  })
  return (moved) => runInBackground(open(moved), report)
}
