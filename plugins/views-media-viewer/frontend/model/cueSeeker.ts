import type { Cue, Recordings, TextRange } from '../types'

export interface CueSeekerOptions {
  readonly recordings: Recordings
  readonly path: string
  readonly isOpen: () => boolean
  /** Settles when the recording has been read once; a seek waits for it. */
  readonly firstRead: Promise<void>
  readonly getSpans: () => readonly Cue[]
  readonly go: (ms: number) => void
  readonly onFailure: (failure: unknown) => void
}

/** Moves the playback to a line of the text, or to the time a place in the text was said. */
export function createCueSeeker(options: CueSeekerOptions) {
  const { recordings, path, isOpen, firstRead, getSpans, go, onFailure } = options
  let requestCount = 0

  /**
   * Seeks playback to the start time of the first of the spans, and returns that time in
   * milliseconds, or null when playback did not seek. A cue time that resolves after a later seek
   * request is dropped.
   */
  async function seekToSpans(...spans: readonly TextRange[]): Promise<number | null> {
    const request = ++requestCount
    await firstRead
    if (!isOpen() || spans.length === 0) return null
    try {
      const ms = await recordings.findCueTime(path, spans[0]!)
      if (!isOpen() || ms === null || request !== requestCount) return null
      go(ms)
      return ms
    } catch (err) {
      onFailure(err)
      return null
    }
  }

  function goToLine(line: number): void {
    const span = getSpans()[line]
    if (span) go(span.from)
  }

  return { seekToSpans, goToLine }
}
