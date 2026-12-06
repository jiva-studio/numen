/** Which references to show: the links the note writes, the links to it, both, or none. */
export type ReferenceMode = 'off' | 'outgoing' | 'incoming' | 'both'

/** Every relation a node can take to the one in focus. */
export type PlexRelation = 'parent' | 'child' | 'jump' | 'reference' | 'sibling'

/** Where a node is positioned relative to the one in focus. */
export type PlexNodeRelation = 'focus' | PlexRelation

/** Where an opened node is shown: in the current pane, or in an adjacent split. */
export type PlexDestination = 'current' | 'split'

/**
 * A node as the caller describes it. The id is opaque: the plex cannot query what
 * it addresses, and the relation is a position in the layout, not a claim about
 * a graph.
 */
export interface PlexNode {
  readonly id: string
  readonly title: string
  readonly relation: PlexNodeRelation
}

/** The end of a line an arrowhead is drawn at, pointing out of the line there. */
export type EdgeArrow = 'from' | 'to'

/**
 * Words set along an edge. A line with one label carries it in the middle, on
 * the line, its letters across it. With two whose records both have a head,
 * each is set near the end its head is at, on its own side, and reads toward that end. Otherwise
 * the first, written in the `from` note, is set near the `from` end and reads from `from` to `to`,
 * and the second, written in the `to` note, is set near the `to` end on the other side and reads back.
 */
export interface EdgeLabel {
  readonly text: string
  readonly end?: EdgeArrow
}

export interface PlexEdge {
  readonly from: string
  readonly to: string
  readonly labels?: readonly EdgeLabel[]
  readonly arrows?: readonly EdgeArrow[]
}

/** One graph: the node in focus and everything shown around it. */
export interface PlexGraph {
  readonly nodes: readonly PlexNode[]
  readonly edges: readonly PlexEdge[]
}
