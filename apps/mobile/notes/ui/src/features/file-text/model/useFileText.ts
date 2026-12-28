import { shallowRef, watch, type Ref } from 'vue'
import type { Timer } from '@numen/mobile-ui'
import { reportFailure, runInBackground } from '@numen/ui'
import { createFailureReporter, type ActionFailure } from '@/shared/lib/actionFailure'
import { t } from '@/shared/lib/t'
import type { FileTextApi } from '../api/fileText'

const REFRESH_DELAY_MS = 2000

/** The transcript shown for the active recording. */
export type FileTextState =
  | { readonly kind: 'loading' | 'ready' | 'pending' }
  | { readonly kind: 'text'; readonly text: string }
  | { readonly kind: 'error'; readonly message: string }

interface FileTextSession {
  readonly path: string
  readonly signal: AbortSignal
  timer?: number
}

/**
 * Reads an opened recording's live text and follows a transcription until its text is whole. A request
 * that failed is reported to `onFailure`; a text that could not be read is the state `error`.
 */
export function useFileText(
  api: FileTextApi,
  timer: Timer,
  path: Readonly<Ref<string>>,
  onFailure: (failure: ActionFailure) => void = () => undefined,
) {
  const reportFailed = createFailureReporter(onFailure)
  const state = shallowRef<FileTextState>({ kind: 'loading' })
  let active: FileTextSession | undefined

  async function read(session: FileTextSession, isPending: boolean): Promise<void> {
    const result = await api.readTranscript(session.path, session.signal)
    if (session.signal.aborted) return
    if (!result.ok) {
      state.value = { kind: 'error', message: result.error }
      return
    }
    const transcript = result.value
    if (transcript === null && !isPending) {
      state.value = { kind: 'ready' }
      return
    }
    if (transcript !== null) {
      const hasText = transcript.isWhole || transcript.text !== ''
      state.value = hasText ? { kind: 'text', text: transcript.text } : { kind: 'pending' }
    }
    if (transcript?.isWhole) return
    session.timer = timer.start(
      () => runInBackground(read(session, true), reportFailure),
      REFRESH_DELAY_MS,
    )
  }

  watch(
    path,
    (opened, _previous, onCleanup) => {
      active = undefined
      if (!opened) return
      const controller = new AbortController()
      const session: FileTextSession = { path: opened, signal: controller.signal }
      active = session
      state.value = { kind: 'loading' }
      onCleanup(() => {
        controller.abort()
        if (session.timer !== undefined) timer.stop(session.timer)
      })
      runInBackground(read(session, false), reportFailure)
    },
    { immediate: true },
  )

  async function transcribe(): Promise<void> {
    const session = active
    if (!session || (state.value.kind !== 'ready' && state.value.kind !== 'error')) return
    state.value = { kind: 'pending' }
    const result = await api.transcribe(session.path, session.signal)
    if (session.signal.aborted) return
    if (!result.ok) {
      state.value = { kind: 'ready' }
      reportFailed(t('fileText.notTranscribed'), result.error)
      return
    }
    await read(session, true)
  }

  return { state, transcribe: () => runInBackground(transcribe(), reportFailure) }
}
