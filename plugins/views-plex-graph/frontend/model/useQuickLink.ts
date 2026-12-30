/**
 * The quick link of a plex tab: a note joined to, or made for, the one a gesture started from.
 */
import { ref } from 'vue'
import { getRelationErrorWords } from '@numen/plugin-sdk'
import type { NodeIdMap } from '../lib/nodeIdMap'
import { findRole } from '../lib/roles'
import type { PlexTabDeps } from './plexDeps'
import type { QuickLinkRequest } from '../lib/plexRequests'
import type { PlexGraph } from '../lib/plexGraph'
import type { PlexView } from './plexTabState'

export function useQuickLink(view: PlexView, deps: PlexTabDeps, map: NodeIdMap) {
  const quickLink = ref<QuickLinkRequest | null>(null)
  let openedFocus = ''
  const openQuickLink = (request: QuickLinkRequest) => {
    openedFocus = view.here.value
    quickLink.value = request
  }

  const dismissQuickLink = () => {
    quickLink.value = null
  }

  const dismissOutdatedQuickLink = (picture: PlexGraph | null) => {
    const open = quickLink.value
    if (!open) return
    if (view.here.value !== openedFocus || !picture?.nodes.some((node) => node.id === open.from)) {
      dismissQuickLink()
    }
  }

  const searchNotes = async (
    query: string,
  ): Promise<readonly { path: string; title: string }[]> => {
    if (!deps.searchNames) return []
    const results = await deps.searchNames(query)
    return results.map((item) => ({ path: item.path, title: item.title }))
  }

  const confirmQuickLink = async (titleOrPath: string, isExisting: boolean) => {
    const active = quickLink.value
    quickLink.value = null
    if (!active) return

    const fromPath = map.getNodePath(active.from)
    if (!fromPath) return

    const role = findRole(deps.relations.roles, active.relation)
    if (!role) return

    if (isExisting) {
      const joined = await deps.relations.join(fromPath, titleOrPath, { role })
      if (!joined.ok) return deps.window.showMessage(getRelationErrorWords(joined.error))
      await view.go(deps.look.activateLinked.value ? titleOrPath : fromPath)
    } else {
      const title = titleOrPath.trim()
      if (!title) return
      const created = await deps.relations.createRelated({ from: fromPath, role, title })
      if (!created.ok) return deps.window.showMessage(getRelationErrorWords(created.error))
      await view.go(deps.look.activateCreated.value ? created.value : fromPath)
    }
  }

  return {
    quickLink,
    openQuickLink,
    dismissQuickLink,
    dismissOutdatedQuickLink,
    searchNotes,
    confirmQuickLink,
  }
}
