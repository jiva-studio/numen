const QUIET_MS = 800
const BOUND_MS = 5000

/**
 * The milliseconds from `now` to the next write of a text that is being typed: a pause after the last edit, and less
 * when the oldest unwritten edit, made at `since`, waits for five seconds before that.
 */
export const getWriteDelay = (since: number, now: number): number =>
  Math.max(0, Math.min(QUIET_MS, since + BOUND_MS - now))
