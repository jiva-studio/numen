/**
 * Props and events of the plex drawing: the edge layer between nodes, and one
 * node.
 */
import type { Ref, VNode } from 'vue'
import type { MenuTrigger } from '@numen/ui'
import type { Drop } from '../../../lib/layout/arrange'
import type { PlexFrame } from '../../../lib/layout/frame'
import type { GestureRole, PlacedNode, Position } from '../../../lib/layout/node'
import type { ExpandedBox } from '../../model/sizing/expansion'
import type { Attention } from '../../model/useAttention'
import type { PlexBehavior } from '../../model/behavior'
import type { PlexRelation, PlexDestination } from '../../../lib/plexGraph'
import type { PlexWidget } from '../../model/plexWidget'
import type { RefTarget } from '../../model/refRegistry'
import type { NodeListeners } from '../../model/useNodeHandlers'
import type { WidgetSide } from '../../model/useWidgetRooms'
import { getRelationName } from '../../../lib/layout/relation'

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

/** How the drawing looks: the titles along the lines, the pill under each title, and the links of the note the pointer is over raised. */
export interface PlexDrawnLook {
  readonly showEdgeLabels: boolean
  readonly showPills: boolean
  readonly highlightLinks: boolean
}

export const DEFAULT_DRAWN_LOOK: PlexDrawnLook = {
  showEdgeLabels: true,
  showPills: true,
  highlightLinks: false,
}

/** The words of a relation: on a line drawn out of a node, and on an item dropped onto the plex. */
export interface PlexWording {
  readonly getRelationName: (relation: PlexRelation) => string
  readonly dropName: (relation: PlexRelation) => string
}

export const DEFAULT_WORDING: PlexWording = {
  getRelationName,
  dropName: getRelationName,
}

/**
 * The views of plugins drawn with every node: `above` and `below` over and under it, `over` across the whole of it in
 * the layer above the nodes, each given the path `getPath` answers for the node.
 */
export interface PlexWidgets {
  readonly above?: readonly PlexWidget[] | undefined
  readonly below?: readonly PlexWidget[] | undefined
  readonly over?: readonly PlexWidget[] | undefined
  readonly getPath?: ((id: string) => string) | undefined
}

/** Where the widgets of a side report their element, to be measured, and whether their views have loaded. */
interface PlexWidgetReports {
  readonly setWidgets: (id: string, side: WidgetSide, element: Element | null) => void
  readonly setReady: (id: string, side: WidgetSide, isReady: boolean | null) => void
}

/**
 * Reaching out of a node and dragging onto the plex: whether a node offers its handle, the gesture out of a node, an
 * item dragged in from outside, and the node a reach is making. `gesture` and `dragging` are the refs they are, so
 * the pointer moving through them redraws the lines it draws and not the notes.
 */
export interface PlexReach {
  readonly canReach: boolean
  readonly gesture?: DrawnGesture | undefined
  readonly dragging?: DrawnDrag | undefined
  readonly pending?: PlexPending | null | undefined
}

export const DEFAULT_REACH: PlexReach = { canReach: true, pending: null }

/** `waiting` holds the nodes whose widgets are drawn, unseen, until the layout is arranged. The widgets wait on the clock of `behavior`. */
export interface PlexViewProps {
  frame: PlexFrame
  viewport: { width: number; height: number }
  nodeSize: { width: number; height: number }
  curvature?: number | undefined
  look?: Partial<PlexDrawnLook>
  wording?: Partial<PlexWording>
  widen?: ((node: PlacedNode) => ExpandedBox | null) | undefined
  widgets?: PlexWidgets | undefined
  widgetReports?: PlexWidgetReports | undefined
  waiting?: readonly PlacedNode[] | undefined
  behavior?: Partial<PlexBehavior>
  reach?: Partial<PlexReach>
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
  hasPills?: boolean
  restHeight?: number
  viewportWidth?: number | undefined
  attention?: Attention
  overlay?: readonly PlexWidget[]
  path?: string
  viewport?: { width: number; height: number } | undefined
}

/** What the box of one node receives. */
export interface PlexNodeBoxProps {
  node: PlacedNode
  box: ExpandedBox
  isGhost: boolean
  isTarget: boolean
  hasPills: boolean
  restHeight?: number
}

/** What a node draws, in its place or in the layer over the others. */
export interface PlexNodeFaceProps {
  node: PlacedNode
  box: ExpandedBox
  isGhost: boolean
  isTarget: boolean
  hasPills: boolean
  restHeight: number
  isHandleVisible: boolean
  handle: Position
  isLifted?: boolean
}

/** What a lifted node draws over the rest of the plex. */
export interface PlexNodeLiftedProps {
  node: PlacedNode
  hue: Record<string, string>
  nodeClasses: readonly (string | Record<string, boolean>)[]
  face: PlexNodeFaceProps
  events: Record<string, (event: PointerEvent) => void>
}

/** The plugin widgets placed around and over one node. */
interface PlexNodeStackWidgets {
  readonly overlay: readonly PlexWidget[]
  readonly above: readonly PlexWidget[]
  readonly below: readonly PlexWidget[]
  readonly path: string
}

/** What one stacked node and its widgets receive from PlexView. */
export interface PlexNodeStackProps {
  node: PlacedNode
  isWaiting: boolean
  gestureRole: GestureRole
  behavior: PlexBehavior
  hasPills: boolean
  nodeSize: { readonly width: number; readonly height: number }
  viewport: { readonly width: number; readonly height: number }
  attention: Attention
  widgets: PlexNodeStackWidgets
  holdNode: (element: RefTarget) => void
  nodeHandlers: NodeListeners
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
  (event: 'open-menu', point: Position, trigger: MenuTrigger): void
  /** The box began to open, or has closed or gone from the drawing. */
  (event: 'settle', resting: boolean): void
  /** The pointer or keyboard focus came onto the node, or left it. */
  (event: 'set-attention', isAttended: boolean): void
}

export interface PlexDrawnSlots {
  /** Content drawn next to a node's title. */
  icon?(props: { node: PlacedNode }): VNode[]
}
