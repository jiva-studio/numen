import { computed } from 'vue'
import { convertNoteGraph } from '../lib/picture'
import type { createNodeIdMap } from '../lib/nodeIdMap'
import type { PlexTabDeps } from './plexDeps'
import type { PlexGraph } from '../lib/plexGraph'
import type { PlexView } from './plexTabState'
import { moveFocus } from './moveFocus'
import { usePlexWidgets } from './usePlexWidgets'

export function usePlexPicture(
  view: PlexView,
  deps: PlexTabDeps,
  map: ReturnType<typeof createNodeIdMap>,
  getName: (path: string) => string,
) {
  const picture = computed<PlexGraph | null>(() => {
    const noteGraph = view.noteGraph.value
    if (!deps.window.isReady.value || !noteGraph) return null
    return convertNoteGraph(noteGraph, map.getNodeId, deps.look.references.value)
  })

  const empty = computed(
    () =>
      deps.window.isReady.value &&
      !view.here.value &&
      !deps.window.openingPath.value &&
      !view.noteGraph.value,
  )

  const dragged = computed<readonly string[]>(() => {
    const here = view.here.value
    if (!deps.window.isReady.value || !view.noteGraph.value || !here) return []
    return deps.window.dragged.value.filter((path) => path !== here)
  })

  const widgets = usePlexWidgets(deps, map, {
    key: deps.tabId,
    here: view.here,
    go: (path) => moveFocus({ view, deps, getName }, path),
  })

  return { view, picture, empty, dragged, creatable: deps.relations.roles, widgets }
}
