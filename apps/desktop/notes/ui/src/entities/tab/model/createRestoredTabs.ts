/**
 * The tabs a window opens again: the tabs its kinds place and the tabs the core kept.
 */
import { getPanes, openTab } from '@numen/workbench'
import type { Workspace } from '@numen/workbench'
import type { AnyTabKind } from '../lib/kinds'
import type { SavedTab } from '../lib/tab'
import { readSavedLayout } from '../lib/savedLayout'
import { createWorkspace } from '../lib/workspace'
import { createTabOpeners } from './tabOperations'
import { showTab, type TabStore } from './tabStore'
import { readKindTitle } from './unavailable'

const comparePlacement = (one: AnyTabKind, other: AnyTabKind): number => {
  // Stryker disable next-line OptionalChaining: comparePlacement is only called on kinds filtered by kind.display.placement.
  const rank = (kind: AnyTabKind) => (kind.display?.placement?.pane === 'main' ? 0 : 1)
  // Stryker disable next-line OptionalChaining,LogicalOperator: comparePlacement is only called on kinds with placement.order defined.
  return (
    rank(one) - rank(other) ||
    (one.display?.placement?.order ?? 0) - (other.display?.placement?.order ?? 0)
  )
}

/** The error callback for a placed kind whose tab failed to open, with the title of the kind. */
type PlacementError = (title: string, error: unknown) => void

async function createPlacedWorkspace(
  kinds: readonly AnyTabKind[],
  createTab: (kind: string) => Promise<string>,
  reportFailure: (kind: string, error: unknown) => Promise<void>,
): Promise<Workspace> {
  const main: string[] = []
  const aside: string[] = []
  for (const one of kinds.filter((kind) => kind.display?.placement).sort(comparePlacement)) {
    try {
      const id = await createTab(one.kind)
      // Stryker disable next-line OptionalChaining: kinds are filtered by kind.display.placement above.
      if (one.display?.placement?.pane === 'main') main.push(id)
      else aside.push(id)
    } catch (error) {
      await reportFailure(one.kind, error)
    }
  }
  return createWorkspace(main, aside)
}

export function createRestoredTabs(store: TabStore) {
  const { open, layout, byKind } = store
  const openers = createTabOpeners(store)

  /** A kind whose tab fails to open is reported to `onError` and omitted from the layout. */
  const openPlacedTabs = async (onError: PlacementError) => {
    const earlier = getPanes(layout.value.root).flatMap((one) => one.tabs)
    layout.value = await createPlacedWorkspace(
      [...byKind.value.values()],
      openers.createTab,
      async (kind, error) => onError(await readKindTitle(kind, store.unavailable), error),
    )
    // Stryker disable next-line ArrowFunction: openTab is idempotent for tabs already placed in the workspace
    const placedItems = new Set(getPanes(layout.value.root).flatMap((one) => one.tabs))
    for (const id of earlier) {
      if (open.value.has(id) && !placedItems.has(id)) layout.value = openTab(layout.value, id)
    }
  }

  const restorePlacedLayout = (saved: readonly SavedTab[], activeId: string) => {
    const main: string[] = []
    const aside: string[] = []
    for (const one of saved) {
      const kind = byKind.value.get(one.kind)
      if (kind?.display?.placement?.pane === 'aside') aside.push(one.id)
      else main.push(one.id)
    }
    layout.value = createWorkspace(main, aside)
    for (const front of [main.at(-1), aside.at(-1)]) {
      if (front) layout.value = openTab(layout.value, front)
    }
    if (open.value.has(activeId)) layout.value = openTab(layout.value, activeId)
  }

  /** Restores the saved tabs and returns whether the session supplied a layout or tabs. */
  const restoreTabs = (saved: readonly SavedTab[], activeId: string, savedLayout?: string) => {
    for (const one of saved) {
      if (!open.value.has(one.id)) openers.openSavedTab(one)
    }
    if (savedLayout) {
      const restored = readSavedLayout(
        savedLayout,
        saved.map((one) => one.id),
      )
      if (restored.ok) {
        layout.value = restored.value
        return true
      }
    }
    if (saved.length === 0) return false
    restorePlacedLayout(saved, activeId)
    return true
  }

  /** A tab the core kept, opened and shown; a tab already open is only shown. */
  const openSavedTab = (saved: SavedTab) => {
    if (!open.value.has(saved.id)) openers.openSavedTab(saved)
    showTab(store, saved.id)
  }

  return {
    openPlacedTabs,
    restoreTabs,
    openSavedTab,
  }
}
