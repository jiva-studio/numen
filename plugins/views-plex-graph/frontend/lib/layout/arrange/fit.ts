import type { PlacedNode, Position } from '../node'
import type { Size } from './options'
import {
  getFootprint,
  getFootprintCenterY,
  NO_ROOM,
  type NodeRoom,
  type PlacementContext,
  type Rooms,
} from './layout/placement'
import type { PlexNode } from '../../../plexGraph'

/** What a box must keep clear of the window: the margin, and the room each note keeps around its pill. */
export interface Fit {
  readonly margin: number
  readonly rooms: ReadonlyMap<string, NodeRoom>
}

export const NO_ROOMS: ReadonlyMap<string, NodeRoom> = new Map()

export function createRoomLookup(
  nodes: readonly PlexNode[],
  room: Rooms | undefined,
): ReadonlyMap<string, NodeRoom> {
  const rooms = new Map<string, NodeRoom>()
  if (!room) return rooms
  for (const node of nodes) rooms.set(node.id, room(node))
  return rooms
}

function isFootprintInside(footprint: Position & Size, viewport: Size, margin: number): boolean {
  return (
    Math.abs(footprint.x) + footprint.width / 2 <= viewport.width / 2 - margin &&
    Math.abs(footprint.y) + footprint.height / 2 <= viewport.height / 2 - margin
  )
}

export function isInside(node: PlacedNode, viewport: Size, { margin, rooms }: Fit): boolean {
  const room = rooms.get(node.id) ?? NO_ROOM
  return isFootprintInside(
    { x: node.x, y: getFootprintCenterY(node.y, room), ...getFootprint(node, room) },
    viewport,
    margin,
  )
}

export function stopAtOutside(
  viewport: Size | undefined,
  margin: number,
  rooms: Fit['rooms'],
): PlacementContext['shouldStop'] {
  return viewport ? (node) => !isInside(node, viewport, { margin, rooms }) : undefined
}

export function isKeptOutside(
  nodes: readonly PlacedNode[],
  keep: ReadonlySet<string> | undefined,
  viewport: Size | undefined,
  fit: Fit,
): boolean {
  return (
    keep !== undefined &&
    viewport !== undefined &&
    nodes.some((node) => keep.has(node.id) && !isInside(node, viewport, fit))
  )
}

export function isInsideWindow(
  nodes: readonly PlacedNode[],
  viewport: Size | undefined,
  fit: Fit,
): boolean {
  return !viewport || nodes.every((node) => isInside(node, viewport, fit))
}
