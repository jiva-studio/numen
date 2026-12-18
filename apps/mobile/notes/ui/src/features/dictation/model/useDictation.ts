import { onScopeDispose, ref, shallowRef, watch, type Ref } from 'vue'
import { reportFailure, runInBackground } from '@numen/ui'
import type { DictationApi } from '../api/dictation'
import type { DictationLanguage } from '../lib/language'
import { WORDS } from '../words'
import {
  createRecordingSession,
  followRecording,
  getDictationText,
  type RecordingSession,
} from './recordingSession'

type RecordStep = 'start' | 'stop' | 'cancel'

function watchMicrophone(
  getApi: () => DictationApi | undefined,
  onError: (sourceId: string, message: string) => void,
): void {
  watch(
    getApi,
    (api, _before, onCleanup) => {
      if (!api) return
      const listener = api.watchMicrophone(({ sourceId, message }) => onError(sourceId, message))
      onCleanup(() =>
        runInBackground(
          listener.then((handle) => handle.remove()),
          reportFailure,
        ),
      )
      runInBackground(listener, reportFailure)
    },
    { immediate: true },
  )
}

/** Fills the message with live speech and keeps the typed text when dictation is cancelled. */
export function useDictation(
  message: Ref<string>,
  getApi: () => DictationApi | undefined,
  getLanguage: () => DictationLanguage = () => 'auto',
) {
  const error = ref<string | null>(null)
  const isFinishing = ref(false)
  const recognition = shallowRef<{ readonly draft: string; readonly start: number }>()
  let active: RecordingSession | undefined
  let latest: RecordingSession | undefined

  function discard(session: RecordingSession): void {
    session.controller.abort()
    if (session.sourceId !== undefined) {
      runInBackground(session.api.close(session.sourceId, true), reportFailure)
      delete session.sourceId
    }
    if (active === session) {
      active = undefined
      isFinishing.value = false
    }
  }

  function fail(session: RecordingSession, reason: string): void {
    if (active !== session) {
      if (latest === session && reason === WORDS.microphoneDenied) error.value = reason
      return
    }
    session.interim = ''
    message.value = getDictationText(session)
    error.value = reason
    discard(session)
  }

  function start(api: DictationApi): void {
    error.value = null
    recognition.value = undefined
    const session = createRecordingSession(api, message.value, getLanguage())
    active = session
    latest = session
    runInBackground(
      followRecording(session, {
        isListening: () => active === session && !isFinishing.value,
        onFrame: (frame) => {
          if (active !== session) return
          const text = frame.text.trim()
          if (frame.isFinal) session.final.push(text)
          session.interim = frame.isFinal ? '' : text
          const draft = getDictationText(session)
          recognition.value = { draft, start: session.before.length }
          message.value = draft
        },
        onError: (why) => fail(session, why),
        onEnd: () => discard(session),
      }),
      reportFailure,
    )
  }

  async function stop(session: RecordingSession): Promise<void> {
    if (isFinishing.value) return
    isFinishing.value = true
    if (session.sourceId === undefined) return
    const answer = await session.api.close(session.sourceId, false)
    if (!answer.ok) fail(session, answer.error)
  }

  function cancel(): void {
    error.value = null
    if (!active) return
    recognition.value = undefined
    message.value = active.before
    discard(active)
  }

  watchMicrophone(getApi, (id, reason) => {
    if (active?.sourceId === id) fail(active, reason || WORDS.microphoneFailed)
  })
  onScopeDispose(() => {
    latest = undefined
    cancel()
  })

  function record(step: RecordStep): void {
    const api = getApi()
    if (step === 'start' && !active && api) start(api)
    if (step === 'stop' && active) runInBackground(stop(active), reportFailure)
    if (step === 'cancel') cancel()
  }

  return { error, recognition, isFinishing, record }
}
