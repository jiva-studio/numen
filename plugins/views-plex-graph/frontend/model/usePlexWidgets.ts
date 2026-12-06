import { getCurrentScope, onScopeDispose, shallowRef } from 'vue'
import type { PlexTabDeps } from './plexDeps'
import type { PlexBoardContext, PlexWidgetSide, PlexWidgetsState } from './plexWidgets'
import type { PlexWidget } from '../plex'
import type { createNodeIdMap } from '../lib/nodeIdMap'

export function usePlexWidgets(
  deps: PlexTabDeps,
  map: ReturnType<typeof createNodeIdMap>,
  board: PlexBoardContext,
): PlexWidgetsState {
  const watchSide = (side: PlexWidgetSide) => {
    const entries = shallowRef<readonly PlexWidget[]>([])
    const handle = deps.watchWidgets?.(side, (items) => {
      entries.value = items.flatMap((item) =>
        item.kind === 'view' ? [{ key: item.key, component: item.component }] : [],
      )
    })
    if (handle && getCurrentScope()) onScopeDispose(() => handle.dispose())
    return entries
  }
  return {
    above: watchSide('above'),
    below: watchSide('below'),
    over: watchSide('over'),
    boardTop: watchSide('boardTop'),
    boardBottom: watchSide('boardBottom'),
    board,
    getPath: map.getNodePath,
  }
}
