import type { PlacedNode } from '../node'
import { admitNodes, fillCells } from './layout/admission'
import {
  NO_ROOM,
  type NodeRoom,
  type NodesByRelation,
  type Placement,
  type PlacementContext,
  type Widths,
} from './layout/placement'
import type { PlexNode } from '../../../types'
import { isInside, isInsideWindow, stopAtOutside } from './fit'
import type { PlexOptions, Size } from './options'

type RoomsById = ReadonlyMap<string, NodeRoom>

export interface LayoutInput {
  readonly request: PlexOptions
  readonly focusNode: PlexNode
  readonly placement: Placement
  readonly createWidths: (laid: PlexOptions) => Widths
}

/**
 * Lays the nodes out at the given options, each keeping the room it is given: the focus, then the placement.
 * A caller that does not need every box passes `shouldStop`.
 */
export function createLayout(input: LayoutInput) {
  const { focusNode, placement, createWidths } = input
  return (
    laid: PlexOptions,
    nodesByRelation: NodesByRelation,
    roomsById: RoomsById,
    limits: Pick<PlacementContext, 'shouldStop' | 'isFitFirst'> = {},
  ) => {
    const width = createWidths(laid)
    const focus: PlacedNode = {
      ...focusNode,
      x: 0,
      y: 0,
      width: width(focusNode),
      height: laid.focusSize.height,
      order: 0,
      opacity: 1,
    }
    return {
      focus,
      placed: placement.place(nodesByRelation, focus, {
        options: laid,
        width,
        room: (node) => roomsById.get(node.id) ?? NO_ROOM,
        ...limits,
      }),
    }
  }
}

export type Layout = ReturnType<typeof createLayout>

export function countNodes(nodesByRelation: NodesByRelation): number {
  return Object.values(nodesByRelation).reduce((total, nodes) => total + nodes.length, 0)
}

const getLargerSet = (first: NodesByRelation, second: NodesByRelation): NodesByRelation =>
  countNodes(second) > countNodes(first) ? second : first

export interface AdmissionInput {
  readonly lay: Layout
  readonly requested: NodesByRelation
  readonly rooms: RoomsById
  readonly viewport: Size | undefined
  readonly margin: number
  /** The packing the window needs and no closer. */
  readonly crowded: PlexOptions
  /** The tightest packing there is. */
  readonly tightest: PlexOptions
}

/**
 * Admission is settled at the crowded packing, measured against the arrangement itself, so a placement of any
 * shape fits the window. Admission is greedy, so a set is also grown from what another packing or shape admitted,
 * and the larger set is kept.
 */
function admitInWindow(input: AdmissionInput, isFitFirst: boolean, seed?: NodesByRelation) {
  const { lay, requested, rooms, viewport, margin, crowded, tightest } = input
  const admitAt = (packing: PlexOptions) =>
    viewport
      ? admitNodes(
          requested,
          (nodesByRelation, shouldStop) =>
            lay(packing, nodesByRelation, rooms, { shouldStop, isFitFirst }).placed,
          (node) => isInside(node, viewport, { margin, rooms }),
        )
      : requested
  const growAt = (packing: PlexOptions, from: NodesByRelation | undefined) => {
    const canHold = (nodesByRelation: NodesByRelation) =>
      isInsideWindow(
        lay(packing, nodesByRelation, rooms, {
          shouldStop: stopAtOutside(viewport, margin, rooms),
          isFitFirst,
        }).placed,
        viewport,
        { margin, rooms },
      )
    return from && canHold(from) ? fillCells(from, requested, canHold) : {}
  }
  const admittedCrowded = getLargerSet(admitAt(crowded), growAt(crowded, seed))
  const isTightestBetter =
    viewport !== undefined &&
    crowded.gap > tightest.gap &&
    countNodes(admittedCrowded) < countNodes(requested)
  const admittedTightest = isTightestBetter
    ? [admitAt(tightest), growAt(tightest, admittedCrowded), growAt(tightest, seed)].reduce(
        getLargerSet,
      )
    : admittedCrowded
  const isTightestChosen = countNodes(admittedTightest) > countNodes(admittedCrowded)
  return {
    packing: isTightestChosen ? tightest : crowded,
    admitted: isTightestChosen ? admittedTightest : admittedCrowded,
    isFitFirst,
  }
}

/** The placement keeps its usual shape, and leaves it only when another shape holds more notes. */
export function chooseAdmission(input: AdmissionInput) {
  const inShape = admitInWindow(input, false)
  const fitFirst =
    countNodes(inShape.admitted) < countNodes(input.requested)
      ? admitInWindow(input, true, inShape.admitted)
      : inShape
  return countNodes(fitFirst.admitted) > countNodes(inShape.admitted) ? fitFirst : inShape
}
