/** How dictated words appear, in milliseconds. */
export const DICTATION_PACE = {
  /** The time between two letters. */
  letterStep: 60,
  /** The time in which one letter fades in. */
  letterFade: 250,
  /** The longest time from the arrival of words until their last letter starts. */
  longestWait: 600,
  /** The time in which a word that replaces another one gets its full opacity. */
  revisionFade: 200,
} as const

/** A letter that still appears. It is drawn from `createdAt` on, and starts to fade in at `startAt`. */
export interface Letter {
  readonly id: number
  readonly text: string
  readonly createdAt: number
  readonly startAt: number
}

const segmenter = new Intl.Segmenter()

/** Splits a text into the letters a person sees. */
export function splitLetters(text: string): readonly string[] {
  return Array.from(segmenter.segment(text), ({ segment }) => segment)
}

/**
 * Gives each waiting letter the time it starts at, evenly one after another. `planned` holds the time each letter had
 * so far, `Infinity` for a new one. With more letters waiting the step is shorter, so that the last one starts within
 * the longest wait. The letters before the first new one never start later than planned.
 */
export function scheduleLetters(
  planned: readonly number[],
  lastStart: number,
  now: number,
): readonly number[] {
  const { letterStep, longestWait } = DICTATION_PACE
  const step = Math.min(letterStep, longestWait / planned.length)
  const firstNew = planned.indexOf(Infinity)
  const first = Math.max(now, lastStart + step)
  let time = first
  return planned.map((plan, index) => {
    if (index < firstNew || firstNew < 0) time = Math.min(plan, first + index * step)
    else if (index > 0) {
      time += Math.min(letterStep, (now + longestWait - time) / (planned.length - index))
    }
    return time
  })
}
