/**
 * The options a plex tab hands its plex: the look settings, set in the window's type.
 */
import { resolveOptions, type PlexOptionsInput } from '../lib/layout/arrange'
import { optionsForType } from '../plex'
import type { PlexLook } from '../plexLook'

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
