/**
 * Props and events of the plex.
 */
import type { VNode } from 'vue'
import type { MenuTrigger, Viewport } from '@numen/ui'
import type { Placement, PlexOptionsInput } from '../lib/layout/arrange'
import type { PlacedNode, Position } from '../lib/layout/node'
import {
  DEFAULT_DRAWN_LOOK,
  type PlexBehavior,
  type PlexDrawnLook,
  type PlexWording,
  type PlexPending,
  type PlexType,
  type PlexWidgets,
  type Probe,
} from '../plex'
import type { PlexGraph, PlexRelation, PlexDestination } from '../lib/plexGraph'

/** How the plex looks: what the drawing shows, the widths of a line and of an outline in pixels, and the length of a move in milliseconds. */
export interface PlexLook extends PlexDrawnLook {
  readonly lineWidth: number
  readonly outlineWidth: number
  readonly duration: number
}

export const DEFAULT_LOOK: PlexLook = {
  ...DEFAULT_DRAWN_LOOK,
  lineWidth: 2,
  outlineWidth: 1,
  duration: 420,
}

/**
 * Dragging out of a node and onto the plex: the relations a drag may make (none turns the gesture off), the distance
 * in pixels before a press is a drag, and the identifiers dragged in from outside.
 */
export interface PlexDrag {
  readonly creatable: readonly PlexRelation[]
  readonly threshold: number
  readonly dragged: readonly string[]
}

export const DEFAULT_DRAG: PlexDrag = {
  creatable: ['parent', 'child', 'jump'],
  threshold: 8,
  dragged: [],
}

/** `pending` is the node a reach is making, drawn as a line until the next graph arrives. */
export interface PlexProps {
  graph: PlexGraph
  options?: PlexOptionsInput
  placement?: Placement
  viewport?: Viewport
  look?: Partial<PlexLook>
  behavior?: Partial<PlexBehavior>
  wording?: Partial<PlexWording>
  drag?: Partial<PlexDrag>
  pending?: PlexPending | null
  readType?: (probe: Probe) => PlexType
  widgets?: PlexWidgets
}

export interface PlexEvents {
  /** A node other than the focus was chosen, by click or by keyboard. */
  (event: 'activate', id: string): void
  /**
   * A node requested on its own: a double click, or a press with Shift held.
   * The second argument is the destination to draw it in, and the focus handles
   * this event like any other node.
   */
  (event: 'show', id: string, showing: PlexDestination): void
  /** Reached out into empty space: make a node in this relation of that one. */
  (event: 'create', from: string, relation: PlexRelation): void
  /** Reached out onto another node: relate the two in this relation. */
  (event: 'link', from: string, to: string, relation: PlexRelation): void
  /**
   * Identifiers dragged in from outside were dropped on the plex: relate each
   * of them to the focus in this relation. The identifiers are those supplied
   * in `drag.dragged`.
   */
  (event: 'bring', dragged: readonly string[], relation: PlexRelation): void
  /**
   * A menu was requested on a node: the node, the screen position, and the
   * trigger. A keypress has no point, so the center of the box is used.
   *
   * Every node emits this, the focus included. The menu content and the effect
   * of choosing an item belong to the caller.
   */
  (event: 'menu', id: string, point: Position, trigger: MenuTrigger): void
  /** The menu requested on a node is closed. */
  (event: 'dismiss'): void
  /** A menu or inspector was requested on an edge between two nodes. */
  (event: 'edge-menu', pair: string, point: Position): void
}

export interface PlexSlots {
  /** What is drawn beside a node's title. A node with none is drawn narrower. */
  icon?(props: { node: PlacedNode }): VNode[]
  /** Content for the neighbors that did not fit, supplied by the caller. */
  overflow?(props: { overflow: readonly [PlexRelation, number][] }): VNode[]
}
