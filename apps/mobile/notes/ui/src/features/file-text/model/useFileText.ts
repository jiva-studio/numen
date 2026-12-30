import { shallowRef, watch, type Ref } from 'vue'
import type { Timer } from '@numen/mobile-ui'
import { reportFailure, runInBackground } from '@numen/ui'
import { createFailureReporter, type ActionFailure } from '@/shared/lib/actionFailure'
import { t } from '@/shared/lib/t'
import type { FileTextApi } from '../api/fileText'
import { createTranscription } from './transcription'

/** The transcript shown for the active recording. */
export type FileTextState =
  | { readonly kind: 'loading' | 'ready' | 'pending' }
  | { readonly kind: 'text'; readonly text: string }
  | { readonly kind: 'stopped'; readonly text: string }
  | {
      readonly kind: 'error'
      readonly message: string
      readonly text?: string
      readonly isFollowing?: boolean
    }

interface Recording {
  readonly vaultId: Readonly<Ref<string>>
  readonly path: Readonly<Ref<string>>
}

/**
 * Reads an opened recording's live text and follows a transcription while it runs. A request
 * that failed is reported to `onFailure`; a text that could not be read is the state `error`.
 */
export function useFileText(
  api: FileTextApi,
  timer: Timer,
  source: Recording,
  onFailure: (failure: ActionFailure) => void = () => undefined,
) {
  const reportFailed = createFailureReporter(onFailure)
  const state = shallowRef<FileTextState>({ kind: 'loading' })
  let active: ReturnType<typeof createTranscription> | undefined

  watch(
    [source.vaultId, source.path],
    ([vaultId, path], _previous, onCleanup) => {
      active = undefined
      if (!vaultId || !path) return
      const session = createTranscription(api, timer, { vaultId, path }, (next) => {
        state.value = next
      })
      active = session
      state.value = { kind: 'loading' }
      onCleanup(session.stop)
      runInBackground(session.open(), reportFailure)
    },
    { immediate: true },
  )

  async function transcribe(): Promise<void> {
    const session = active
    const previous = state.value
    if (!session || !['ready', 'error', 'stopped'].includes(previous.kind)) return
    if (previous.kind === 'error' && previous.isFollowing) return
    state.value = { kind: 'pending' }
    const result = await session.start()
    if (result) {
      state.value = previous
      reportFailed(t('fileText.notTranscribed'), result.error)
    }
  }

  return { state, transcribe: () => runInBackground(transcribe(), reportFailure) }
}
