import { computed, onScopeDispose, ref, shallowRef, type Ref } from 'vue'
import { reportFailure, runInBackground } from '@numen/ui'
import { t } from '@/shared/lib/t'
import { NOT_ALLOWED, type DictationApi } from '../api/dictation'
import {
  applyRecordingFrame,
  createRecordingSession,
  discardRecording,
  followRecording,
  getDictationText,
  stopRecording,
  type RecordingSession,
} from './recordingSession'
import { useMicrophone } from './useMicrophone'

type RecordStep = 'start' | 'stop' | 'cancel'

function createOutcome() {
  const error = ref<string | null>(null)
  const refused = shallowRef<object | null>(null)
  const report = (reason: string): void => {
    if (reason === NOT_ALLOWED) refused.value = {}
    else error.value = reason
  }
  return { error, refused, report }
}

/**
 * Fills the message with live speech and keeps the typed text when dictation is cancelled. `level` is the loudness of
 * the microphone from 0 to 1, and 0 while no dictation records. A dictation refused because speech may not leave the
 * phone gives no error but a new `refused`.
 */
export function useDictation(
  message: Ref<string>,
  getApi: () => DictationApi | undefined,
  getLanguage: () => string = () => '',
) {
  const { error, refused, report } = createOutcome()
  const stage = ref<'idle' | 'recording' | 'finishing'>('idle')
  const isRecording = computed(() => stage.value === 'recording')
  const isFinishing = computed(() => stage.value === 'finishing')
  const recognition = shallowRef<{ readonly draft: string; readonly start: number }>()
  let active: RecordingSession | undefined
  let latest: RecordingSession | undefined

  function discard(session: RecordingSession): void {
    discardRecording(session)
    if (active !== session) return
    active = undefined
    stage.value = 'idle'
  }

  function fail(session: RecordingSession, reason: string): void {
    if (active !== session) {
      if (latest === session && reason === t('dictation.microphoneDenied')) error.value = reason
      return
    }
    session.interim = ''
    message.value = getDictationText(session)
    report(reason)
    discard(session)
  }

  function start(api: DictationApi): void {
    error.value = null
    recognition.value = undefined
    const session = createRecordingSession(api, message.value, getLanguage())
    active = session
    latest = session
    stage.value = 'recording'
    runInBackground(
      followRecording(session, {
        isListening: () => active === session && isRecording.value,
        onFrame: (frame) => {
          if (active !== session) return
          recognition.value = applyRecordingFrame(session, frame)
          message.value = recognition.value.draft
        },
        onError: (why) => fail(session, why),
        onEnd: () => discard(session),
      }),
      reportFailure,
    )
  }

  async function stop(session: RecordingSession): Promise<void> {
    if (isFinishing.value) return
    stage.value = 'finishing'
    const answer = await stopRecording(session)
    if (!answer.ok) fail(session, answer.error)
  }

  function cancel(): void {
    error.value = null
    if (!active) return
    recognition.value = undefined
    message.value = active.before
    discard(active)
  }

  const level = useMicrophone(getApi, {
    isRecording,
    getSourceId: () => active?.sourceId,
    onError: (reason) => active && fail(active, reason || t('dictation.microphoneFailed')),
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

  return { error, refused, recognition, isRecording, isFinishing, level, record }
}
