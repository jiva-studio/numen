import { wait } from '@numen/core-client'

/** How long the page waits before it follows a stream of the core again after the stream ended or failed. */
const RETRY_DELAY_MS = 1000

/** Waits the pause before a stream of the core is followed again. */
export const waitToFollowAgain = (): Promise<void> => wait(RETRY_DELAY_MS)
