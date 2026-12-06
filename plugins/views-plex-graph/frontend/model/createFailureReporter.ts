import { formatErrorMessage } from '@numen/plugin-sdk'
import type { PlexTabDeps } from '../plexDeps'

/** Shows what failed in a message of the window. */
export const createFailureReporter =
  (deps: PlexTabDeps) =>
  (error: unknown): void =>
    deps.window.showMessage(formatErrorMessage(error))
