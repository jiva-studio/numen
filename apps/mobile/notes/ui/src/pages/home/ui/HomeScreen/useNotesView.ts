import type { SlotView } from '@numen/plugin-sdk'
import { computed, type Ref } from 'vue'
import type { useRecentNotes } from '@/entities/note'
import type { NotesViewProps } from '../NotesView/NotesView.types'
import type { useNewNote } from '../../model/useNewNote'
import type { useSearch } from '../../model/useSearch'
import type { useVaultItems } from '../../model/useVaultItems'

export function useNotesView(
  items: ReturnType<typeof useVaultItems>,
  recent: ReturnType<typeof useRecentNotes>,
  search: ReturnType<typeof useSearch>,
  newNote: ReturnType<typeof useNewNote>,
  recentActions: Readonly<Ref<readonly SlotView[]>>,
) {
  return computed<NotesViewProps>(() => ({
    files: items.files.value,
    isListing: items.isListing.value,
    recent: recent.recent.value,
    recentActions: recentActions.value,
    fresh: recent.fresh.value,
    query: search.query.value,
    textHits: search.textSearch.value.hits,
    groups: search.textSearch.value.groups,
    isSearchPending: search.textSearch.value.isPending,
    downloading: items.downloading.value,
    newTitle: newNote.title.value,
  }))
}
