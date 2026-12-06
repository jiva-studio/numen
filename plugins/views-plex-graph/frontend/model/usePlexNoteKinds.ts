import { shallowRef, watch } from 'vue'
import { getRenamedPath, NOTE_TYPE } from '@numen/plugin-sdk'
import { getNoteTypes, getTabKinds } from '../lib/picture'
import type { createNodeIdMap } from '../lib/nodeIdMap'
import type { NoteType, PathRename } from '../lib/noteGraph'
import type { PlexView } from './plexTabState'

/** What the tab last learnt of a note: its type and the tab kind the core chose for it. */
interface KnownKind {
  readonly type: NoteType
  readonly tabKind: string | undefined
}

export function usePlexNoteKinds(view: PlexView, map: ReturnType<typeof createNodeIdMap>) {
  const known = shallowRef<ReadonlyMap<string, KnownKind>>(new Map())

  watch(
    () => view.noteGraph.value,
    (noteGraph) => {
      if (!noteGraph) return
      const tabKinds = getTabKinds(noteGraph)
      const next = new Map(known.value)
      for (const [path, type] of getNoteTypes(noteGraph)) {
        next.set(path, { type, tabKind: tabKinds.get(path) })
      }
      known.value = next
    },
    { immediate: true, flush: 'sync' },
  )

  const followMoves = (renames: readonly PathRename[]): void => {
    known.value = new Map(
      [...known.value].map(([path, kind]) => [getRenamedPath(renames, path) || path, kind]),
    )
  }

  const getType = (node: string): NoteType =>
    known.value.get(map.getNodePath(node))?.type ?? NOTE_TYPE

  const getTabKind = (node: string): string | undefined =>
    known.value.get(map.getNodePath(node))?.tabKind

  return { getType, getTabKind, followMoves }
}
