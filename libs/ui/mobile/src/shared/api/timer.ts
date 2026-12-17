/** A one-shot timer a component takes as a parameter, so a test can fire it at will. */
export interface Timer {
  readonly start: (run: () => void, delay: number) => number
  readonly stop: (handle: number) => void
}

/** The browser's timer. */
export const browserTimer: Timer = {
  start: (run, delay) => Number(globalThis.setTimeout(run, delay)),
  stop: (handle) => globalThis.clearTimeout(handle),
}
