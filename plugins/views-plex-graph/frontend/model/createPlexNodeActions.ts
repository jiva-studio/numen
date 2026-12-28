import { getRelationErrorWords } from '@numen/plugin-sdk'
import { findRole } from '../lib/roles'
import type { createNodeIdMap } from '../lib/nodeIdMap'
import { t } from '../lib/t'
import type { PathRename } from '../lib/noteGraph'
import type { PlexTabDeps } from './plexDeps'
import type { PlexDestination, PlexRelation } from '../lib/plexGraph'
import type { QuickLinkRequest } from '../lib/plexRequests'
import type { PlexView } from './plexTabState'
import { moveFocus } from './moveFocus'

export function createPlexNodeActions(options: {
  view: PlexView
  tabDeps: PlexTabDeps
  map: ReturnType<typeof createNodeIdMap>
  getName: (path: string) => string
  openQuickLink: (request: QuickLinkRequest) => void
  followKindMoves: (renames: readonly PathRename[]) => void
}) {
  const { view, tabDeps: deps, map, getName, openQuickLink, followKindMoves } = options
  const activate = (node: string) => moveFocus({ view, deps, getName }, map.getNodePath(node))

  const addNode = async (from: string, relation: PlexRelation, pos?: { x: number; y: number }) => {
    if (pos) {
      openQuickLink({ from, relation, at: pos })
      return
    }
    const path = map.getNodePath(from)
    const role = findRole(deps.relations.roles, relation)
    if (!path || !role) return
    const made = await deps.relations.createRelated({ from: path, role })
    if (!made.ok) return deps.window.showMessage(getRelationErrorWords(made.error))
    await view.go(path)
  }

  const joinNodes = async (from: string, to: string, relation: PlexRelation) => {
    const one = map.getNodePath(from)
    const other = map.getNodePath(to)
    const role = findRole(deps.relations.roles, relation)
    if (!one || !other || !role) return
    const joined = await deps.relations.join(one, other, { role })
    if (!joined.ok) return deps.window.showMessage(getRelationErrorWords(joined.error))
    await view.go(deps.look.activateLinked.value ? other : one)
  }

  const dropNodes = async (nodes: readonly string[], relation: PlexRelation) => {
    const here = view.here.value
    const role = findRole(deps.relations.roles, relation)
    if (!here || !role) return

    const notJoined: string[] = []
    let hasJoinedAny = false

    for (const path of nodes) {
      if (path === here) continue
      if ((await deps.relations.join(here, path, { role })).ok) hasJoinedAny = true
      else notJoined.push(getName(path))
    }

    if (notJoined.length > 0)
      deps.window.showMessage(t('plex.notJoined', { names: notJoined.join(', ') }))
    if (hasJoinedAny) await view.go(here)
  }

  const openNode = (node: string, how: PlexDestination = 'current') => {
    const path = map.getNodePath(node)
    if (path) deps.window.openNote(path, { title: getName(path), showing: how })
  }

  const followMoves = (renames: readonly PathRename[]) => {
    view.lifecycle.followMoves(renames)
    map.updateRenamedNodes(renames)
    followKindMoves(renames)
  }

  return {
    activate,
    addNode,
    joinNodes,
    dropNodes,
    openNode,
    followMoves,
    getName,
  }
}
