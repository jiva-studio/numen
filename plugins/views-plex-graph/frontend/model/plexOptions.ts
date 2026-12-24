/**
 * The options and the look a plex tab hands its plex: the look settings, the options set in the window's type.
 */
import { resolveOptions, type PlexOptionsInput } from '../lib/layout/arrange'
import { optionsForType } from '../plex'
import type { PlexLook } from './plexLook'

/** The look at the type size `type`. */
export function getPlexOptions(look: PlexLook, type: number): PlexOptionsInput {
  const designed = resolveOptions({
    focusScale: look.focusSize.value,
    padding: { inline: look.pillPaddingSides.value, block: look.pillPaddingEnds.value },
    room: look.noteRoom.value,
    alignToGrid: look.alignToGrid.value,
    routing: { curvature: look.lineCurvature.value },
  })
  return optionsForType(type, designed)
}

/** What the look sets of the drawing itself: the pills, the lines and the length of a move. */
export const getDrawnLook = (look: PlexLook) => ({
  showPills: look.showPills.value,
  highlightLinks: look.highlightLinks.value,
  duration: look.animationLength.value,
  lineWidth: look.lineThickness.value,
  outlineWidth: look.outlineThickness.value,
})
