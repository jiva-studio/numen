/**
 * The state of one plex: the related notes it shows and how it navigates.
 *
 * A plex tab holds one of these and nothing else: the vault is read once for
 * the whole window, and notifies every plex when to query again.
 */
import { ref } from 'vue'
import { formatErrorMessage, getRenamedPath } from '@numen/plugin-sdk'
import { createRequestGuard } from '@numen/ui'
import { areNoteGraphsEqual } from '../lib/picture'
import { t } from '../lib/t'
import type { NoteGraph, PathRename } from '../lib/noteGraph'

/** The one query a plex makes of the vault: the related notes of a note. */
export interface RelatedNoteQueries {
  listRelatedNotes(paths: readonly string[], depth: 1): Promise<readonly NoteGraph[]>
}

export function usePlexView(core: RelatedNoteQueries) {
  const noteGraph = ref<NoteGraph | null>(null)
  /** The note this plex shows, as requested. */
  const here = ref('')
  /** What this plex could not show, in words the window sets up for it. */
  const error = ref('')
  /**
   * The note a vault change requests again: one whose response has not arrived,
   * or one the vault did not hold yet. Empty when there is none, and the plex
   * then requests `here`.
   */
  const nextPath = ref('')

  /**
   * Whether the first note graph is still on its way, so an empty plex is distinguished from one that has nothing to show.
   */
  const isLoading = ref(true)

  /** Two responses can be in flight — a click while a change is being followed. */
  const guard = createRequestGuard()

  async function go(path: string) {
    if (!guard.open()) return
    const mine = guard.acquireRequest()
    nextPath.value = path
    try {
      const [answer] = await core.listRelatedNotes([path], 1)
      if (!mine.isCurrent) return
      if (!answer?.focus.path) {
        error.value = t('plex.notInVault', { path })
        return
      }
      error.value = ''
      nextPath.value = ''
      here.value = path
      if (!areNoteGraphsEqual(noteGraph.value, answer)) noteGraph.value = answer
    } catch (caughtError) {
      if (!mine.isCurrent) return
      nextPath.value = ''
      error.value = formatErrorMessage(caughtError)
    } finally {
      if (mine.isCurrent) isLoading.value = false
    }
  }

  const followMoves = (renames: readonly PathRename[]) => {
    const nextHere = getRenamedPath(renames, here.value)
    const nextRequested = getRenamedPath(renames, nextPath.value)
    if (!nextHere && !nextRequested) return
    if (nextHere) here.value = nextHere
    if (nextRequested) nextPath.value = nextRequested
    guard.cancel()
  }

  const close = () => {
    guard.close()
  }

  const warm = (path: string) => {
    if (!path || !guard.open()) return
    core
      .listRelatedNotes([path], 1)
      .then(([answer]) => {
        if (!answer?.related.length) return
        const counts = new Map<string, number>()
        const candidates: string[] = []
        for (const related of answer.related) {
          const count = counts.get(related.relation) ?? 0
          if (count < 16) {
            counts.set(related.relation, count + 1)
            candidates.push(related.path)
          }
        }
        if (candidates.length > 0) return core.listRelatedNotes(candidates, 1)
      })
      .catch(() => undefined)
  }

  return {
    noteGraph,
    here,
    error,
    nextPath,
    isLoading,
    go,
    warm,
    lifecycle: { followMoves, close },
  }
}
