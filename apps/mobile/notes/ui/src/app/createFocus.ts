import { ref, shallowRef } from 'vue'
import type { NoteRequest } from '@/entities/note'
import type { ActionFailure } from '@/shared/lib/actionFailure'

/** The note in the center of Plex, the page a plugin asked the home screen for, and the failure a plugin reported. */
export function createFocus() {
  const lastPath = ref<string | null>(null)
  const plexPath = ref<string | null>(null)
  const requested = shallowRef<NoteRequest | null>(null)
  const failure = shallowRef<ActionFailure | null>(null)
  return {
    lastPath,
    plexPath,
    requested,
    failure,
    /** Sets the note for Plex to move to, so the note Plex moved to by itself is not the one it shows any more. */
    setLastPath: (path: string): void => {
      lastPath.value = path
      plexPath.value = null
    },
    open: (path: string): void => {
      requested.value = { path }
    },
    showFailure: (next: ActionFailure): void => {
      failure.value = next
    },
    clear: (): void => {
      lastPath.value = null
      plexPath.value = null
      requested.value = null
      failure.value = null
    },
  }
}
