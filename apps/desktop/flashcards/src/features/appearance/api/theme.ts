/** The theme service of the application, as the window's appearance reads and writes it. */
import { createStreamReader, type ThemeClient } from '@numen/core-client'
import { createWindowAppearance as createWorkbenchAppearance } from '@numen/workbench'

export type { ThemeClient }

/** The window appearance over the themes of the application, following them with the core's follower. */
export const createWindowAppearance = (
  deps: Omit<Parameters<typeof createWorkbenchAppearance>[0], 'createStreamReader'>,
) => createWorkbenchAppearance({ ...deps, createStreamReader })
