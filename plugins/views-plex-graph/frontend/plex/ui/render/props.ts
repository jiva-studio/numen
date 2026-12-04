/**
 * Props and events of the plex drawing: the edge layer between nodes, and one
 * node.
 */
import type { Ref, VNode } from 'vue'
import type { Clock, MenuTrigger } from '@numen/ui'
import type { Drop } from '../../../lib/layout/arrange'
import type { PlexFrame } from '../../../lib/layout/frame'
import type { GestureRole, PlacedNode, Position } from '../../../lib/layout/node'
import type { ExpandedBox } from '../../model/sizing/expansion'
import type { Attention } from '../../model/useAttention'
import type { PlexBehavior } from '../../model/behavior'
import type { PlexRelation, PlexDestination, PlexWidget } from '../../../types'
import type { WidgetSide } from '../../model/useWidgetRooms'

/** A gesture reaching out from a node, as the drawing reads it: where it began, where the pointer is, and what it would end in. */
export interface DrawnGesture {
  readonly from: Ref<string | null>
  readonly at: Ref<Position | null>
  readonly outcome: Ref<Drop | null>
}

/** An item dragged over the plex from outside it, as the drawing reads it. */
export interface DrawnDrag {
  readonly at: Ref<Position | null>
  readonly relation: Ref<PlexRelation | null>
}

export interface PlexPending {
  from: string
  at: Position
}

/** `waiting` holds the nodes whose widgets are drawn, unseen, until the layout is arranged. `gesture` and `dragging` are passed as the refs they are, so the pointer moving through them redraws the lines it draws and not the notes. */
export interface PlexViewProps {
  frame: PlexFrame
  viewport: { width: number; height: number }
  nodeSize: { width: number; height: number }
  ghostSize?: { width: number; height: number } | undefined
  showEdgeLabels?: boolean
  showPills?: boolean
  highlightLinks?: boolean
  canReach?: boolean
  relationName?: (relation: PlexRelation) => string
  widen?: ((node: PlacedNode) => ExpandedBox | null) | undefined
  widgetsAbove?: readonly PlexWidget[] | undefined
  widgetsBelow?: readonly PlexWidget[] | undefined
  widgetsOver?: readonly PlexWidget[] | undefined
  getPath?: ((id: string) => string) | undefined
  setWidgets?: ((id: string, side: WidgetSide, element: Element | null) => void) | undefined
  setReady?: ((id: string, side: WidgetSide, isReady: boolean | null) => void) | undefined
  waiting?: readonly PlacedNode[] | undefined
  clock?: Clock | undefined
  behavior?: PlexBehavior
  gesture?: DrawnGesture | undefined
  dragging?: DrawnDrag | undefined
  pending?: PlexPending | null
  dropName?: (relation: PlexRelation) => string
  curvature?: number | undefined
}

export interface PlexViewEvents {
  /** A node was chosen. The identifier is the caller's, returned unchanged. */
  (event: 'activate', id: string): void
  /** A node was requested to open on its own, with its destination. */
  (event: 'show', id: string, showing: PlexDestination): void
  /** A gesture began at a node's handle. */
  (event: 'reach', id: string, pointer: PointerEvent): void
  /** A handle was pressed from the keyboard, where there is nowhere to drag. */
  (event: 'ask', id: string): void
  /** A menu was requested on a node, with its position and trigger. */
  (event: 'menu', id: string, point: Position, trigger: MenuTrigger): void
  /** A menu or inspector was requested on an edge. */
  (event: 'edge-menu', pair: string, point: Position): void
}

/** `attention` is what the drawing attends to: a node stays on only while the attention is on no other node. */
export interface PlexNodeProps {
  node: PlacedNode
  gestureRole?: GestureRole
  expanded?: ExpandedBox | null
  behavior?: PlexBehavior
  showPills?: boolean
  restHeight?: number
  viewportWidth?: number | undefined
  attention?: Attention
  overlay?: readonly PlexWidget[]
  path?: string
  viewport?: { width: number; height: number } | undefined
}

/** What a node draws, in its place or in the layer over the others. */
export interface PlexNodeFaceProps {
  node: PlacedNode
  box: ExpandedBox
  isGhost: boolean
  isTarget: boolean
  showPills: boolean
  restHeight: number
  isHandleVisible: boolean
  handle: Position
  isLifted?: boolean
}

export interface PlexNodeEvents {
  /** The node was chosen by click or keyboard. The caller identifies the node. */
  (event: 'activate'): void
  /**
   * The node was requested to open on its own, with its destination. The
   * modifier key is interpreted here, so the event carries the resulting
   * destination.
   */
  (event: 'show', showing: PlexDestination): void
  /** A gesture began at the handle, and the pointer is dragging it. */
  (event: 'reach', pointer: PointerEvent): void
  /** The handle was pressed from the keyboard, where there is nowhere to drag. */
  (event: 'ask'): void
  /**
   * A menu was requested on this node, with its position and trigger. A key
   * press has no pointer position, so the center of the box is used.
   */
  (event: 'menu', point: Position, trigger: MenuTrigger): void
  /** The box began to open, or has closed or gone from the drawing. */
  (event: 'settle', resting: boolean): void
  /** The pointer or keyboard focus came onto the node, or left it. */
  (event: 'attend', isAttended: boolean): void
}

export interface PlexDrawnSlots {
  /** Content drawn next to a node's title. */
  icon?(props: { node: PlacedNode }): VNode[]
}
