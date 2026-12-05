/**
 * The state of one recording tab: playback position, transcript cues, the current cue,
 * the edited text, a live text without times shown as it is, the page that frames the
 * player while there is no media, and whether its text can be created.
 */
import { useTranscriptDraft } from './draft'
import { createTranscriptFollow } from './transcriptFollow'
import { createCueSeeker } from './cueSeeker'
import { createTranscriptContent } from './transcriptContent'
import { useTranscriptLines } from './lines'
import { usePlayback } from './playback'
import { createMediaTypeProbe, player, type MediaTypeProbe } from './player'
import type { Player } from './mediaPlayer'
import type { Recordings, TextRange } from '../types'

export type TranscriptState = ReturnType<typeof useTranscript>

/** How long the words have to have been still before they are written. */
const WRITE_IDLE_MS = 800

/** What the window hands one recording tab, beside the application and the path. */
export interface TranscriptOptions {
  audioPlayer?: Player
  idleMs?: number
  plays?: MediaTypeProbe
}

export function useTranscript(recordings: Recordings, path: string, how: TranscriptOptions = {}) {
  let isOpen = true
  const getOpenState = () => isOpen

  const playback = usePlayback(
    how.audioPlayer ?? player,
    how.plays ?? createMediaTypeProbe(),
    getOpenState,
  )
  const content = createTranscriptContent({
    recordings,
    path,
    isOpen: getOpenState,
    hasTimes: () => lines.timed.value,
    onRead: (source, text) => {
      playback.source.setSource(source)
      draft.setText(text)
    },
    onReplace: () => draft.drop(),
  })
  const { cues, isWorking, error, isEditable } = content.state
  const draft = useTranscriptDraft({
    cues,
    isEditable,
    error,
    idleMs: how.idleMs ?? WRITE_IDLE_MS,
    isOpen: getOpenState,
    write: (next) => recordings.writeTranscript(path, next),
  })
  const lines = useTranscriptLines(cues, draft.prose)
  const { firstRead, stop: stopWatching } = content.watch()

  const follow = createTranscriptFollow({
    spans: lines.spans,
    times: lines.times,
    isWorking,
    getPosition: () => playback.progress.now.value,
  })

  const seeker = createCueSeeker({
    recordings,
    path,
    isOpen: getOpenState,
    firstRead,
    getSpans: () => lines.spans.value,
    go: (ms) => playback.controls.go(ms),
    onFailure: content.reportFailure,
  })

  const close = () => {
    draft.keep().catch(content.reportFailure)
    playback.controls.pause()
    isOpen = false
    stopWatching()
    draft.stop()
  }

  return {
    path,
    playback,
    draft,
    lines,
    content: {
      cues,
      isArticle: content.state.isArticle,
      pageUrl: content.state.pageUrl,
      isWorking,
      isLoading: content.state.isLoading,
      isEditable,
      error,
      firstRead,
      note: follow.note,
      current: follow.current,
      following: follow.following,
      setFollowing: follow.setFollowing,
      setWorking: content.setWorking,
      reload: content.reload,
    },
    options: { isStartable: content.state.isStartable, start: content.createText },
    navigation: seeker,
    lifecycle: { reportFailure: content.reportFailure, close },
  }
}
