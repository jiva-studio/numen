/**
 * Tab state, window registration, and interactions for an open plex graph tab.
 */
import { getFileName } from '@numen/plugin-sdk'
import { createNodeIdMap } from '../lib/nodeIdMap'
import type { PlexTabDeps } from './plexDeps'
import type { PlexTabState, PlexView } from './plexTabState'
import { createFailureReporter } from './createFailureReporter'
import { createPlexNodeActions } from './createPlexNodeActions'
import { useLinkInspector } from './useLinkInspector'
import { usePlexMenu } from './usePlexMenu'
import { usePlexNoteKinds } from './usePlexNoteKinds'
import { usePlexPicture } from './usePlexPicture'
import { useQuickLink } from './useQuickLink'

export type { PlexTabDeps, PlexTabState }

function getPlexNodeName(noteGraph: PlexView['noteGraph']['value'], path: string): string {
  if (noteGraph?.focus.path === path && noteGraph.focus.title) return noteGraph.focus.title
  const foundNode = noteGraph?.related.find((one) => one.path === path)
  return foundNode?.title || getFileName(path).replace(/\.md$/, '')
}

export function createPlexTab(view: PlexView, deps: PlexTabDeps): PlexTabState {
  const map = createNodeIdMap()
  const getName = (path: string): string => getPlexNodeName(view.noteGraph.value, path)
  const canvas = usePlexPicture(view, deps, map, getName)
  const { getType, getTabKind, followMoves } = usePlexNoteKinds(view, map)

  const quickLink = useQuickLink(view, deps, map)
  const inspector = useLinkInspector(
    view,
    { editor: deps.relations, showMessage: deps.window.showMessage },
    map,
    getName,
  )

  const nodes = createPlexNodeActions({
    view,
    tabDeps: deps,
    map,
    getName,
    openQuickLink: quickLink.openQuickLink,
    followKindMoves: followMoves,
  })
  const menu = usePlexMenu({
    map,
    tabDeps: deps,
    getName,
    getType,
    getTabKind,
    showCreated: (path) =>
      view.go(deps.look.activateCreated.value || !view.here.value ? path : view.here.value),
    dismissOthers: (reason) => {
      if (reason === 'explicit') quickLink.dismissQuickLink()
      inspector.dismissOutdatedLinkInspector()
    },
  })

  const reportFailure = createFailureReporter(deps)

  return {
    reportFailure,
    canvas,
    menu,
    nodes,
    quickLink,
    inspector,
    look: deps.look,
  }
}
