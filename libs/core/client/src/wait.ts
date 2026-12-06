/** What time is to a caller of `wait`: it runs a function after a delay. A test passes its own. */
export interface Clock {
  readonly setTimeout: (run: () => void, ms: number) => unknown
}

const SYSTEM_CLOCK: Clock = { setTimeout: (run, ms) => setTimeout(run, ms) }

/** Settles after the given milliseconds of the clock. */
export const wait = (ms: number, clock: Clock = SYSTEM_CLOCK): Promise<void> =>
  new Promise<void>((resolve) => clock.setTimeout(resolve, ms))
