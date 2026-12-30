import { computed, type Ref } from 'vue'
import { useRecentNotes } from '@/entities/note'
import type { ActionFailure } from '@/shared/lib/actionFailure'
import type { useNavigationStack } from '../../model/useNavigationStack'
import { useNewNote } from '../../model/useNewNote'
import { useSearch } from '../../model/useSearch'
import { useVaultItems } from '../../model/useVaultItems'
import type { HomeScreenProps } from './HomeScreen.types'
import { useNotesView } from './useNotesView'

interface NoteReports {
  readonly onFocus: (path: string) => void
  readonly onFailure: (failure: ActionFailure) => void
}

/** The notes and files of the vault on the home screen: their list, the search over them, and the note being made. */
export function useHomeNotes(
  props: HomeScreenProps,
  pages: ReturnType<typeof useNavigationStack>,
  view: Ref<string>,
  { onFocus, onFailure }: NoteReports,
) {
  const { timer, storage } = props.device
  const recent = useRecentNotes(props.vault.id, storage, timer)
  const items = useVaultItems({
    files: props.files,
    notes: props.notes,
    timer,
    watch: props.watchVault,
    pages,
    getFocus: () => props.plexPath,
    onOpenNote: recent.remember,
    onFocus,
    onFailure,
  })
  const search = useSearch(props.files, { ...items, view }, timer, onFailure)
  const newNote = useNewNote({
    notes: props.notes,
    files: () => items.files.value,
    search,
    focus: () => props.plexPath || items.openingPath.value,
    onCreated: recent.add,
    onFocus,
    onFailure,
  })
  /** What the foot shows of the search. */
  const footSearch = computed(() => ({
    ...search.textSearch.value,
    downloading: items.downloading.value,
    newNote: newNote.shown.value,
  }))
  return { items, search, footSearch, newNote, notesView: useNotesView(items, recent, search, newNote) }
}
