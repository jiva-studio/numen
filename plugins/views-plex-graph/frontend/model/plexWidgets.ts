import type { Ref } from 'vue'
import type { PlexWidget } from '../plex'

/** The place of a node a slot of widgets is drawn in: over it, under it, or across the whole of it. */
export type PlexWidgetSide = 'above' | 'below' | 'over' | 'boardTop' | 'boardBottom'

/** The widgets drawn over, under and across each node, the path of the note of a node, and the board the views of the board slots are given. */
export interface PlexWidgetsState {
  readonly above: Readonly<Ref<readonly PlexWidget[]>>
  readonly below: Readonly<Ref<readonly PlexWidget[]>>
  readonly over: Readonly<Ref<readonly PlexWidget[]>>
  readonly boardTop: Readonly<Ref<readonly PlexWidget[]>>
  readonly boardBottom: Readonly<Ref<readonly PlexWidget[]>>
  readonly board: PlexBoardContext
  getPath(node: string): string
}

/** The board a tab draws, as its slot views see it. */
export interface PlexBoardContext {
  readonly key: string
  readonly here: Readonly<Ref<string>>
  go(path: string): void
}
