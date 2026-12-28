/**
 * Sends a tab with its saved state to another open window or a new window, and opens a tab
 * sent from another window.
 */
import { win } from '@numen/ui'
import { formatError } from '@/shared/api/errors'
import { wait as waitMs } from '@/shared/api/wait'
import type { Result } from '@numen/result'
import {
  formatSavedState,
  parseSavedTab,
  type MovedTab,
  type Tab,
  type TabMoveError,
  type WindowTabs,
} from '@/entities/tab'
import type { Notes } from '@/shared/model/command'
import type { MessageWriter } from '@/shared/model/notices/messages'
import type { TabMoveApi } from '../api/tab-move'
import {
  ACCEPT_ATTEMPTS,
  ACCEPT_RETRY_MS,
  getPlaceAt,
  getPlaceOver,
  MOVE_ERROR_KEYS,
  type PaneRect,
  type Point,
} from '../lib/move'
import { t } from '@/shared/lib/t'

export interface TabMoverDeps {
  readonly api: Pick<TabMoveApi, 'detachTab' | 'moveTab'>
  readonly windowId: string
  readonly windowTabs: Pick<WindowTabs, 'tabs'>
  readonly notes: Pick<Notes, 'isAsking' | 'flushPending'>
  readonly closeTab: (id: string) => Promise<boolean>
  readonly writeMessage: MessageWriter
  readonly getPaneRect: (id: string) => PaneRect | null
}

export function createTabMover(deps: TabMoverDeps) {
  const getTitleOf = (id: string): string =>
    deps.windowTabs.tabs.tabs.value.find((tab) => tab.id === id)?.title ?? ''

  /**
   * Flushes pending writes of the tab and returns it with its saved state. Returns null for a
   * tab id that is not open or a tab that is asking.
   */
  const readTab = async (id: string): Promise<Tab | null> => {
    if (!deps.windowTabs.tabs.getTab(id) || deps.notes.isAsking(id)) return null
    await deps.notes.flushPending(id)
    const one = deps.windowTabs.tabs.getTab(id)
    if (!one || deps.notes.isAsking(id)) return null
    return {
      id,
      kind: one.kind.kind,
      path: one.kind.address?.getOpenTab?.(one.state).path ?? '',
      title: getTitleOf(id),
      state: formatSavedState(one.kind.address?.getState?.(one.state)),
    }
  }

  /** Reads the tab and sends it; closes the source tab when the send succeeds. */
  const sendTab = async (
    id: string,
    send: (tab: Tab) => Promise<Result<void, TabMoveError>>,
    failureKey: 'tabMove.notDetached' | 'tabMove.notMoved',
  ): Promise<void> => {
    try {
      const tab = await readTab(id)
      if (!tab) {
        if (deps.windowTabs.tabs.getTab(id)) deps.writeMessage(t('tabMove.asking'), 'error')
        return
      }
      const result = await send(tab)
      if (!result.ok) {
        deps.writeMessage(t(failureKey, { reason: t(MOVE_ERROR_KEYS[result.error]) }), 'error')
      } else if (!(await deps.closeTab(id))) deps.writeMessage(t('tabMove.stillOpen'), 'error')
    } catch (error) {
      deps.writeMessage(t(failureKey, { reason: formatError(error) }), 'error')
    }
  }

  const sendDetach = (id: string, place: PaneRect): Promise<void> =>
    sendTab(id, (tab) => deps.api.detachTab(tab, place), 'tabMove.notDetached')

  /** Opens a tab in a new window at a screen point, with the size of the pane of the tab. */
  const detachTabAt = (id: string, point: Point): Promise<void> =>
    sendDetach(id, getPlaceAt(point, deps.getPaneRect(id)))

  /** Opens a tab in a new window over the pane of the tab, with its size. */
  const detachTabInPlace = (id: string): Promise<void> =>
    sendDetach(id, getPlaceOver(deps.getPaneRect(id), { x: win.screenX, y: win.screenY }))

  /** Moves a tab into another open window. */
  const moveTabTo = (id: string, targetWindowId: string): Promise<void> =>
    sendTab(id, (tab) => deps.api.moveTab(deps.windowId, targetWindowId, tab), 'tabMove.notMoved')

  return { detachTab: detachTabAt, detachTabInPlace, moveTab: moveTabTo }
}

export interface MovedTabOpenerDeps {
  readonly windowTabs: Pick<WindowTabs, 'tabs' | 'restored'>
  readonly closeTab: (id: string) => Promise<boolean>
  readonly acceptMove: (tabId: string, moveId: string) => Promise<Result<void, TabMoveError>>
  readonly focusWindow: () => Promise<void>
  readonly wait?: (ms: number) => Promise<void>
  readonly onError: (error: unknown) => void
}

/**
 * Sends AcceptTabMove through `acceptTabMove` once `waitFirst` settles, so that a report of the
 * tabs made before the tab opened does not reach the core after the accept.
 */
export const createMoveAcceptor =
  (acceptTabMove: TabMoveApi['acceptTabMove'], windowId: string, waitFirst: () => Promise<void>) =>
  (tabId: string, moveId: string): Promise<Result<void, TabMoveError>> =>
    waitFirst().then(() => acceptTabMove(windowId, tabId, moveId))

/** Opens a tab sent from another window as the active tab and focuses the window. */
export function createMovedTabOpener(deps: MovedTabOpenerDeps) {
  const wait = deps.wait ?? waitMs
  const focus = deps.focusWindow
  /**
   * Sends AcceptTabMove, and sends it again after a thrown request. The core returns success for
   * a repeated accept of a completed move, so a success result means the move completed.
   */
  const accept = async (moved: MovedTab): Promise<Result<void, TabMoveError>> => {
    for (let attempt = 1; ; attempt++) {
      try {
        return await deps.acceptMove(moved.tab.id, moved.moveId)
      } catch (error) {
        if (attempt >= ACCEPT_ATTEMPTS) throw error
        await wait(ACCEPT_RETRY_MS)
      }
    }
  }

  return async (moved: MovedTab): Promise<void> => {
    try {
      const wasOpen = deps.windowTabs.tabs.getTab(moved.tab.id) !== null
      deps.windowTabs.restored.openSavedTab(parseSavedTab(moved.tab))
      const result = await accept(moved)
      if (!result.ok) {
        if (!wasOpen) await deps.closeTab(moved.tab.id)
        return
      }
      await focus()
    } catch (error) {
      // The outcome of the move is unknown, so the tab stays open here.
      deps.onError(error)
    }
  }
}
