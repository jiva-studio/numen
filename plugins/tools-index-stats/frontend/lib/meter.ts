/**
 * The speed of embedding and the time of the last change of the counts, from the answers the view
 * reads. The meter knows only the changes that happened while the view asked.
 */

/** How far back the speed of embedding is measured. */
export const SPEED_WINDOW_MS = 10_000

const MIN_SPAN_MS = 1_000

/** The numbers of the index the meter watches. */
export interface MeterCounts {
  readonly vectors: number
  readonly chunks: number
  readonly sources: number
}

interface Sample {
  readonly takenAt: number
  readonly vectors: number
}

/** What the meter has observed so far; `last` is undefined before the first observation. */
export interface MeterState {
  readonly samples: readonly Sample[]
  readonly last?: MeterCounts
  readonly changedAt?: number
}

/** What the meter derives: the vectors embedded each second, and the instant the counts last changed. */
export interface MeterReading {
  readonly speed?: number
  readonly changedAt?: number
}

export const EMPTY_METER: MeterState = { samples: [] }

function isSameCounts(a: MeterCounts, b: MeterCounts): boolean {
  return a.vectors === b.vectors && a.chunks === b.chunks && a.sources === b.sources
}

function getChangedAt(state: MeterState, now: number, counts: MeterCounts): number | undefined {
  return state.last !== undefined && !isSameCounts(state.last, counts) ? now : state.changedAt
}

/**
 * Records the counts seen at the instant, in milliseconds, and returns the new state with what the
 * meter derives. The speed is the rise of the vector count between the oldest observation inside the
 * window and this one; a fall of the count, from a deleted source, is no speed.
 */
export function observe(
  state: MeterState,
  now: number,
  counts: MeterCounts,
): { readonly state: MeterState; readonly reading: MeterReading } {
  const changedAt = getChangedAt(state, now, counts)
  const timing = changedAt === undefined ? {} : { changedAt }
  if (counts.chunks <= counts.vectors) {
    return { state: { samples: [], last: counts, ...timing }, reading: timing }
  }
  const samples = [
    ...state.samples.filter((one) => now - one.takenAt <= SPEED_WINDOW_MS),
    { takenAt: now, vectors: counts.vectors },
  ]
  const next: MeterState = { samples, last: counts, ...timing }
  const oldest = samples[0] ?? { takenAt: now, vectors: counts.vectors }
  const span = now - oldest.takenAt
  if (span < MIN_SPAN_MS) return { state: next, reading: timing }
  const speed = Math.max(0, ((counts.vectors - oldest.vectors) * 1000) / span)
  return { state: next, reading: { ...timing, speed } }
}
