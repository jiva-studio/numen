import { computed, shallowRef, watch } from 'vue'
import { reportFailure, runInBackground } from '@numen/ui'
import type { VaultFile } from '@/entities/file'
import type { NoteApi, NoteLink, NoteRole } from '@/entities/note'
import { formatCallClause } from '@/shared/api/errors'
import { createFailureReporter, type ActionFailure } from '@/shared/lib/actionFailure'
import { t } from '@/shared/lib/t'
import { getNewTitle } from '../lib/newTitle'

/** What making a note reads and whom it tells. */
interface NoteCreateDeps {
  readonly notes: Pick<NoteApi, 'createNote' | 'createRelatedNote'>
  readonly files: () => readonly VaultFile[]
  readonly query: () => string
  readonly focus: () => string
  readonly onCreated: (path: string, isToFocus: boolean) => void
  readonly onFailure: (failure: ActionFailure) => void
}

/** A note waiting for its role: its title and the note it is to be linked to, both as they were at Create. */
interface Choosing {
  readonly title: string
  readonly from: string
}

/**
 * Making a note called after the query of a search, offered as `title` unless a note already has it. `create` makes
 * it on its own. `start` is Create on the plex: with a note in `focus` (empty while the plex has none) it waits for
 * `choose` to say what the new note is to that note, and without one it makes the note on its own and asks
 * `onCreated` to focus it. A change of the query or of the focus drops the wait. A note that is not made is reported
 * to `onFailure`.
 */
export function useNoteCreate(deps: NoteCreateDeps) {
  const title = computed(() => getNewTitle(deps.files(), deps.query()))
  const reportFailed = createFailureReporter(deps.onFailure)
  const choosing = shallowRef<Choosing | null>(null)

  watch([deps.query, deps.focus], () => {
    choosing.value = null
  })

  async function make(name: string, link: NoteLink | null, isToFocus: boolean): Promise<void> {
    try {
      const made = link
        ? await deps.notes.createRelatedNote(link.from, link.role, name)
        : await deps.notes.createNote(name)
      if (made.ok) deps.onCreated(made.value, isToFocus)
      else reportFailed(t('noteCreate.notCreated', { title: name }), made.error)
    } catch (why) {
      reportFailed(t('noteCreate.notCreated', { title: name }), formatCallClause(why))
    }
  }

  const run = (name: string, link: NoteLink | null, isToFocus: boolean): void => {
    if (name) runInBackground(make(name, link, isToFocus), reportFailure)
  }

  return {
    title,
    isChoosing: computed(() => choosing.value !== null),
    /** The title of the note the new one is to be linked to, empty while no role is being chosen. */
    linkedTitle: computed(
      () => deps.files().find((file) => file.path === choosing.value?.from)?.title ?? '',
    ),
    create: (): void => run(title.value, null, false),
    start: (): void => {
      const from = deps.focus()
      if (from && title.value) choosing.value = { title: title.value, from }
      else run(title.value, null, true)
    },
    choose: (role: NoteRole): void => {
      const waiting = choosing.value
      choosing.value = null
      if (waiting) run(waiting.title, { from: waiting.from, role }, false)
    },
  }
}
