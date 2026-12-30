import { onMounted, ref } from 'vue'
import { reportFailure, runInBackground } from '@numen/ui'
import type { NoteApi } from '@/entities/note'
import { formatCallClause } from '@/shared/api/errors'
import { createFailureReporter, type ActionFailure } from '@/shared/lib/actionFailure'
import { t } from '@/shared/lib/t'

/**
 * The note the vault opens with, which becomes the focus once the screen is drawn; a vault with no note gives an empty
 * focus, so Plex can say the vault is empty. `read` asks for the note again, and `isReading` holds until it is known.
 */
export function useOpeningNote(
  notes: Pick<NoteApi, 'getOpeningPath'>,
  onFocus: (path: string) => void,
  onFailure: (failure: ActionFailure) => void,
) {
  const reportFailed = createFailureReporter(onFailure)
  const path = ref('')
  const isReading = ref(true)

  async function focusOpeningNote(): Promise<void> {
    try {
      path.value = (await notes.getOpeningPath()) ?? ''
      onFocus(path.value)
    } catch (why) {
      reportFailed(t('home.firstNoteNotOpened'), formatCallClause(why))
    } finally {
      isReading.value = false
    }
  }

  const read = (): void => {
    isReading.value = true
    runInBackground(focusOpeningNote(), reportFailure)
  }

  onMounted(read)

  return { path, isReading, read }
}
