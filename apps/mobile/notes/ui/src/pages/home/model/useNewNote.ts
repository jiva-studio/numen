import { computed, type Ref } from 'vue'
import type { VaultFile } from '@/entities/file'
import type { NoteApi, NoteRole } from '@/entities/note'
import { useNoteCreate } from '@/features/note-create'

/** What making a note from the search of the home screen reads and whom it tells. */
interface NewNoteDeps {
  readonly notes: NoteApi
  readonly files: () => readonly VaultFile[]
  readonly search: { readonly query: Ref<string>; readonly isSearching: Ref<boolean> }
  readonly focus: () => string
  readonly onCreated: (path: string) => void
  readonly onFocus: (path: string) => void
  readonly onError: (text: string) => void
}

/**
 * The note the search of the home screen offers to make, as the foot draws it. Making it closes the search, except
 * while its role to the plex `focus` is being chosen. Each note made goes to `onCreated`; one made on the plex while
 * nothing is in focus becomes the focus through `onFocus`.
 */
export function useNewNote(deps: NewNoteDeps) {
  const creating = useNoteCreate({
    notes: deps.notes,
    files: deps.files,
    query: () => deps.search.query.value,
    focus: deps.focus,
    onCreated: (path, isToFocus) => {
      deps.onCreated(path)
      if (isToFocus) deps.onFocus(path)
    },
    onError: deps.onError,
  })
  const closeSearch = (): void => {
    deps.search.isSearching.value = false
  }

  return {
    title: creating.title,
    shown: computed(() => ({ title: creating.title.value, isChoosing: creating.isChoosing.value })),
    /** Makes the note from the notes, on its own. */
    create: (): void => {
      closeSearch()
      creating.create()
    },
    /** Create on the plex: asks for the role of the note while a note is in focus, and makes it otherwise. */
    start: (): void => {
      creating.start()
      if (!creating.isChoosing.value) closeSearch()
    },
    choose: (role: NoteRole): void => {
      creating.choose(role)
      closeSearch()
    },
  }
}
