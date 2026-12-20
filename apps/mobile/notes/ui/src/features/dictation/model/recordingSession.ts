import type { DictationApi, DictationFrame } from '../api/dictation'
import type { DictationLanguage } from '../lib/language'
import { createDictationMeasurements } from './dictationMeasurements'

/** One microphone capture and its recognized text. */
export interface RecordingSession {
  readonly before: string
  readonly language: DictationLanguage | Promise<DictationLanguage>
  readonly api: DictationApi
  readonly controller: AbortController
  readonly final: string[]
  interim: string
  sourceId?: string
}

/** A microphone capture beginning from the text the field holds. */
export function createRecordingSession(
  api: DictationApi,
  before: string,
  language: DictationLanguage | Promise<DictationLanguage>,
): RecordingSession {
  return { api, before, language, controller: new AbortController(), final: [], interim: '' }
}

interface RecordingListener {
  isListening(): boolean
  onError(error: string): void
  onFrame(this: void, frame: DictationFrame): void
  onEnd(): void
}

/** Starts the microphone, sends the captured audio for recognition and measures each wait. */
export async function followRecording(
  session: RecordingSession,
  listener: RecordingListener,
): Promise<void> {
  const measurements = createDictationMeasurements()
  const opened = await session.api.open()
  if (!opened.ok) {
    listener.onError(opened.error)
    return
  }
  measurements.openAudio()
  session.sourceId = opened.value
  if (!listener.isListening()) {
    listener.onEnd()
    return
  }
  const language = await session.language
  if (session.controller.signal.aborted) return
  const answer = await session.api.follow(
    opened.value,
    session.controller.signal,
    (frame) => {
      measurements.receiveFrame()
      const before = getDictationText(session)
      listener.onFrame(frame)
      if (getDictationText(session) !== before) measurements.changeText()
    },
    language,
  )
  measurements.publish()
  if (!answer.ok) {
    listener.onError(answer.error)
    return
  }
  listener.onEnd()
}

export function applyRecordingFrame(session: RecordingSession, frame: DictationFrame) {
  const text = frame.text.trim()
  if (frame.isFinal) session.final.push(text)
  session.interim = frame.isFinal ? '' : text
  return { draft: getDictationText(session), start: session.before.length }
}

/** Joins the already typed message and the recognized speech. */
export function getDictationText(session: RecordingSession): string {
  const heard = [...session.final, session.interim].filter(Boolean).join(' ')
  if (heard === '') return session.before
  const separator = session.before === '' || /\s$/u.test(session.before) ? '' : ' '
  return session.before + separator + heard
}
