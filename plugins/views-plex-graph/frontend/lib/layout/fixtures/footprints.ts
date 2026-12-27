/** The box of a placed note together with its room, computed here and not by the arrangement, and the boxes that lie over each other. */
import type { NodeRoom } from '../arrange/layout/placement'
import type { PlacedNode } from '../node'

/** The outer edges of a note with its room, in the coordinates of the plex. */
export interface Footprint {
  readonly id: string
  readonly minX: number
  readonly maxX: number
  readonly minY: number
  readonly maxY: number
}

const ROUNDING = 1e-6

/** Returns the box of the pill of a node and the room it keeps over and under it. */
export const getFootprint = (node: PlacedNode, room?: NodeRoom): Footprint => {
  const halfWidth = Math.max(node.width, room?.width ?? 0) / 2
  return {
    id: node.id,
    minX: node.x - halfWidth,
    maxX: node.x + halfWidth,
    minY: node.y - node.height / 2 - (room?.top ?? 0),
    maxY: node.y + node.height / 2 + (room?.bottom ?? 0),
  }
}

/** Whether two boxes share an area; boxes that touch do not. */
export const isOverlapping = (one: Footprint, other: Footprint): boolean =>
  one.minX < other.maxX - ROUNDING &&
  other.minX < one.maxX - ROUNDING &&
  one.minY < other.maxY - ROUNDING &&
  other.minY < one.maxY - ROUNDING

/** Returns the pairs that overlap, each as its two identifiers. */
export const findOverlaps = (footprints: readonly Footprint[]): string[] =>
  footprints.flatMap((one, index) =>
    footprints
      .slice(index + 1)
      .filter((other) => isOverlapping(one, other))
      .map((other) => `${one.id} / ${other.id}`),
  )
