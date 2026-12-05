/**
 * Turn a graph into a frame: request, fit to the window, admit, place, route.
 *
 * Pure — the same inputs give the same numbers on any machine. Nothing here
 * reads the clock, measures text or touches the DOM: the width of a title is
 * supplied as a number by the renderer.
 */
import type { LabelType } from '../edge'
import { getExtent, type PlexFrame } from '../frame'
import { assertGraph } from '../graph'
import type { PlacedNode, Position } from '../node'
import { countOverflow, requestNodes } from './layout/admission'
import { chooseAdmission, createLayout } from './admit'
import {
  createRoomLookup,
  isInside,
  isInsideWindow,
  isKeptOutside,
  NO_ROOMS,
  stopAtOutside,
  type Fit,
} from './fit'
import { clusters } from './layout/clusters'
import { measureCrowding, packOptions } from './layout/crowding'
import { applyRoom } from './look'
import { resolveOptions, type PlexOptions, type PlexOptionsInput, type Size } from './options'
import {
  getFootprint,
  getFootprintCenterY,
  NO_ROOM,
  type NodeRoom,
  type Placement,
  type NodesByRelation,
  type PlacementContext,
  type Rooms,
  type Widths,
} from './layout/placement'
import { createRouting } from './edges/routing'
import { routeEdges } from './edges/routeEdges'
import { placeTitles } from './edges/titles'
import type { PlexGraph, PlexNode, PlexRelation } from '../../../types'

/**
 * `room` is the space a note keeps over and under its pill; a note without one keeps none.
 * `only` limits the notes that may be admitted to a set a former arrangement chose; the window still cuts them.
 * `keep` is the set of notes a former arrangement showed: exactly they are placed, so a change of the rooms moves
 * the notes and adds none. The packing and the shape are chosen as for the arrangement that showed them, so the same
 * inputs give the same positions. When the rooms have grown so that a kept note lies outside the window,
 * the notes are admitted again among the kept ones, and the others are counted as not shown.
 */
export interface ArrangeInput {
  readonly options?: PlexOptionsInput | undefined
  readonly placement?: Placement | undefined
  readonly measure?: ((node: PlexNode) => number) | undefined
  readonly measureLabel?: ((label: string) => number) | undefined
  readonly labelType?: LabelType | undefined
  readonly room?: Rooms | undefined
  readonly keep?: ReadonlySet<string> | undefined
  readonly only?: ReadonlySet<string> | undefined
}

export function arrangePlex(
  graph: PlexGraph,
  {
    options,
    placement = clusters,
    measure,
    measureLabel,
    labelType,
    room,
    keep,
    only,
  }: ArrangeInput = {},
): PlexFrame {
  const request = applyRoom(resolveOptions(options))
  const focusNode = assertGraph(graph)
  const everyone = requestNodes(graph.nodes, request)
  const requested = requestKept(everyone, only)
  const rooms = createRoomLookup(graph.nodes, room)

  const lay = createLayout({
    request,
    focusNode,
    placement,
    createWidths: (laid) => createWidthLookup(laid, measure, request),
  })

  // Packed as closely as this window needs and no closer, so a gap closes, and without `measure` a box
  // narrows, before a note is given up. With `measure` a box keeps the width of its title: packing does not narrow it.
  // arrange.frames.test.ts records the packing the probes choose. The widgets are left out of it:
  // a pill is the same size with widgets as without, and the widgets then cost notes.
  const crowded = measureCrowding(request, (packed) =>
    isInsideWindow(
      lay(packed, everyone, NO_ROOMS, {
        shouldStop: stopAtOutside(packed.viewport, packed.margin, NO_ROOMS),
      }).placed,
      packed.viewport,
      { margin: packed.margin, rooms: NO_ROOMS },
    ),
  )

  const { viewport, margin } = crowded
  // The probes of the packing leave out the rooms, so a packing they find loose can still cut notes that the tightest packing holds.
  const tightest = packOptions(request, 0)
  const chosen = chooseAdmission({ lay, requested, rooms, viewport, margin, crowded, tightest })
  const { packing: resolved, admitted, isFitFirst } = chosen

  // The gaps stay as packed: they close in a crowded window and never open to fill a roomy one.
  const fit: Fit = { margin, rooms }
  const finalLayout = lay(resolved, keep ? addKept(admitted, requested, keep) : admitted, rooms, {
    isFitFirst,
  })
  const { focus } = finalLayout
  if (isKeptOutside(finalLayout.placed, keep, viewport, fit)) {
    return arrangePlex(graph, {
      options,
      placement,
      measure,
      measureLabel,
      labelType,
      room,
      only: keep,
    })
  }
  const placed = selectShown(finalLayout.placed, keep, viewport, fit)
  const overflow = keep
    ? countOverflow(graph.nodes, requestKept(requested, keep))
    : addDropped(countOverflow(graph.nodes, admitted), finalLayout.placed, placed)
  const nodes = [focus, ...placed]

  const byId = new Map(nodes.map((node) => [node.id, node]))
  const edgeRouting = createRouting(resolved, measureLabel, labelType)
  const edges = placeTitles(routeEdges(graph.edges, byId, edgeRouting), nodes, edgeRouting, rooms)

  return { nodes, edges, extent: getExtent(nodes), overflow }
}

function selectShown(
  laid: readonly PlacedNode[],
  keep: ReadonlySet<string> | undefined,
  viewport: Size | undefined,
  fit: Fit,
): readonly PlacedNode[] {
  if (keep) return laid.filter((node) => keep.has(node.id))
  if (viewport) return laid.filter((node) => isInside(node, viewport, fit))
  return laid
}

function createWidthLookup(
  options: PlexOptions,
  measure: ((node: PlexNode) => number) | undefined,
  settings: PlexOptions,
): Widths {
  return (node) => {
    const isFocus = node.relation === 'focus'
    if (!measure) return isFocus ? options.focusSize.width : options.nodeSize.width
    const widest = isFocus ? settings.focusSize.width : settings.nodeSize.width
    // The focus pill is the box its title would have as a neighbor, made larger.
    const measured = measure(node)
    if (!Number.isFinite(measured)) {
      return isFocus ? options.focusSize.width : options.nodeSize.width
    }
    const box = Math.max(options.minWidth, measured)
    return Math.min(widest, isFocus ? box * options.focusScale : box)
  }
}

function requestKept(
  requested: NodesByRelation,
  keep: ReadonlySet<string> | undefined,
): NodesByRelation {
  if (!keep) return requested
  return Object.fromEntries(
    Object.entries(requested).map(([relation, nodes]) => [
      relation,
      nodes.filter((node) => keep.has(node.id)),
    ]),
  )
}

function addKept(
  admitted: NodesByRelation,
  requested: NodesByRelation,
  keep: ReadonlySet<string>,
): NodesByRelation {
  return Object.fromEntries(
    Object.entries(requested).map(([relation, nodes]) => {
      const admittedIds = new Set(admitted[relation as PlexRelation]?.map((node) => node.id))
      return [relation, nodes.filter((node) => keep.has(node.id) || admittedIds.has(node.id))]
    }),
  )
}

function addDropped(
  overflow: Partial<Record<PlexRelation, number>>,
  laid: readonly PlacedNode[],
  inside: readonly PlacedNode[],
): Partial<Record<PlexRelation, number>> {
  const insideIds = new Set(inside.map((node) => node.id))
  const total = { ...overflow }
  for (const node of laid) {
    if (insideIds.has(node.id) || node.relation === 'focus') continue
    total[node.relation] = (total[node.relation] ?? 0) + 1
  }
  return total
}
