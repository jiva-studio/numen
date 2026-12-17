import { computed, onMounted, ref, toValue, type MaybeRefOrGetter } from 'vue'
import { reportFailure, runInBackground } from '@numen/ui'
import type { NoteApi } from '@/entities/note'

/** The note in focus on the plex: the one it last moved to, and the opening note of the vault until it moves. */
export function usePlexFocus(
  notes: NoteApi,
  lastPath: MaybeRefOrGetter<string | null | undefined>,
) {
  const openingPath = ref('')
  onMounted(() => {
    runInBackground(
      notes.getOpeningPath().then((path) => {
        openingPath.value = path ?? ''
      }),
      reportFailure,
    )
  })
  return computed(() => toValue(lastPath) ?? openingPath.value)
}
