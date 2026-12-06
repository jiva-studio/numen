import type { Ref } from 'vue'
import type { ReferenceMode } from '../lib/plexGraph'

/** How the plex is drawn, as the plugin settings hold it, followed as they change. */
export interface PlexLook {
  readonly references: Readonly<Ref<ReferenceMode>>
  readonly showPills: Readonly<Ref<boolean>>
  readonly highlightLinks: Readonly<Ref<boolean>>
  readonly activateCreated: Readonly<Ref<boolean>>
  readonly activateLinked: Readonly<Ref<boolean>>
  readonly pillPaddingSides: Readonly<Ref<number>>
  readonly pillPaddingEnds: Readonly<Ref<number>>
  readonly focusSize: Readonly<Ref<number>>
  readonly animationLength: Readonly<Ref<number>>
  readonly lineThickness: Readonly<Ref<number>>
  readonly outlineThickness: Readonly<Ref<number>>
  readonly lineCurvature: Readonly<Ref<number>>
  readonly noteRoom: Readonly<Ref<number>>
  readonly alignToGrid: Readonly<Ref<boolean>>
}
