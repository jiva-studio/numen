import type { PlexTabDeps, PlexView } from '../types'
import { createFailureReporter } from './createFailureReporter'

/** What moving the focus to a note needs. */
export interface FocusMover {
  readonly view: PlexView
  readonly deps: PlexTabDeps
  readonly getName: (path: string) => string
}

export function moveFocus({ view, deps, getName }: FocusMover, path: string): void {
  if (!path) return
  view.go(path).catch(createFailureReporter(deps))
  deps.window.onSelectPath?.(path, getName(path))
}
