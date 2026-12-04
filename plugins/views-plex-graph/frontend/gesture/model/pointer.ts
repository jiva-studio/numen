/**
 * The pointer over a plex: reaching out of a node, and an item dragged onto the plex from outside it. The plex
 * reports the shape of each, and the application decides what the drop writes.
 */
import type { Drop, PlexOptions, Size } from '../../lib/layout/arrange'
import type { PlexFrame } from '../../lib/layout/frame'
import type { PlexRelation } from '../../types'
import { usePlexDrag } from './drag'
import { usePlexGesture } from './gesture'

/** The relations a drag may make, the distance in pixels before a press is a drag, and the identifiers dragged in. */
export interface PointerRule {
  readonly creatable: readonly PlexRelation[]
  readonly threshold: number
  readonly dragged: readonly string[]
}

/**
 * What the pointer reads of the plex, and where it reports: `commit` takes the drop a gesture out of a node ended in,
 * `bring` the items dragged in from outside and their relation to the focus.
 */
export interface PlexPointerDeps {
  readonly getFrame: () => PlexFrame
  readonly getOptions: () => PlexOptions
  readonly getViewport: () => Size
  readonly getSurface: () => SVGSVGElement | null
  readonly getRule: () => PointerRule
  readonly commit: (drop: Drop) => void
  readonly bring: (dragged: readonly string[], relation: PlexRelation) => void
}

/** The gesture out of a node and the drag onto the plex, both within the relations the rule allows. */
export function usePlexPointer(deps: PlexPointerDeps) {
  const gesture = usePlexGesture({
    getFrame: deps.getFrame,
    getOptions: deps.getOptions,
    getRelations: () => deps.getRule().creatable,
    getThreshold: () => deps.getRule().threshold,
    commit: deps.commit,
  })
  const dragging = usePlexDrag({
    getSurface: deps.getSurface,
    getDragged: () => deps.getRule().dragged,
    getFrame: deps.getFrame,
    getOptions: deps.getOptions,
    getViewport: deps.getViewport,
    getAllowedRelations: () => deps.getRule().creatable,
    getThreshold: () => deps.getRule().threshold,
    commit: deps.bring,
  })
  return { gesture, dragging }
}
