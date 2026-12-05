/** A frame moving towards each new graph. */
import { onScopeDispose, shallowRef, watch, type Ref } from 'vue'
import type { PlacedNode } from '../../lib/layout/node'
import { arrangePlex, type NodeRoom } from '../../lib/layout/arrange'
import type { ArrangeInput } from '../../lib/layout/arrange'
import type { PlexFrame } from '../../lib/layout/frame'
import { createFrameMover } from './frameMover'
import { browserClock, type Clock } from '@numen/ui'
import type { PlexGraph } from '../../types'

export { browserClock, type Clock }

/** `waiting` holds the nodes of the next arrangement that the frame does not hold yet, which stay mounted, hidden, until the frame holds them: the nodes whose widgets are measured, and the nodes the frame is about to show. */
export interface PlexTransition {
  readonly frame: Ref<PlexFrame>
  readonly waiting: Ref<readonly PlacedNode[]>
  readonly isMoving: Ref<boolean>
}

/**
 * The plex is arranged only when `isReady` holds for the nodes it would show.
 * `isActive` holds once the plex may be arranged at all: not before the window has reported its size.
 * `hasWidgets` holds when the nodes carry widgets, which are measured before any node is shown.
 */
export interface PlexTransitionOptions {
  readonly getDuration: () => number
  readonly clock?: Clock | undefined
  readonly isReady?: ((ids: readonly string[]) => boolean) | undefined
  readonly isActive?: (() => boolean) | undefined
  readonly hasWidgets?: (() => boolean) | undefined
}

/** The room the nodes that are not shown had when the shown nodes were chosen: their widgets are gone, and the others are laid out as they were. */
function createLeftOut(getGraph: () => PlexGraph) {
  const rooms = new Map<string, NodeRoom>()
  return {
    clear: (): void => rooms.clear(),
    apply: (room: ArrangeInput['room']): ArrangeInput['room'] =>
      room && ((node) => rooms.get(node.id) ?? room(node)),
    keep: (ids: ReadonlySet<string>, room: ArrangeInput['room']): void => {
      if (!room) return
      for (const node of getGraph().nodes) {
        if (!ids.has(node.id)) rooms.set(node.id, room(node))
      }
    },
  }
}

/** One arrangement waits for the next frame at most; a new arrangement cancels the one that waits. */
function createFrameGate(clock: Clock) {
  let isPending = false
  let id = 0
  return {
    cancel: (): void => {
      id += 1
      isPending = false
    },
    isPending: (): boolean => isPending,
    schedule: (run: () => void): void => {
      isPending = true
      const mine = id
      clock.schedule(() => {
        if (mine === id) run()
      })
    },
  }
}

/** The rooms of the shown nodes, written so that two of them can be compared. */
const serializeRooms = (
  graph: PlexGraph,
  shown: ReadonlySet<string> | undefined,
  room: ArrangeInput['room'],
): string | undefined =>
  shown &&
  JSON.stringify(
    graph.nodes.filter((node) => shown.has(node.id)).map((node) => room?.(node)),
  )

/** The nodes the window holds without any widget, whose widgets are measured. */
function getCandidates(graph: PlexGraph, given: ArrangeInput) {
  const { nodes } = arrangePlex(graph, { ...given, room: undefined })
  return { nodes, ids: new Set(nodes.map((node) => node.id)) }
}

/**
 * Hold a frame that moves towards each new graph. One arriving
 * mid-movement re-aims from wherever the plex has got to.
 * For each new graph or input the nodes the window holds without any widget are chosen, and their widgets are mounted,
 * hidden, to be measured. Once they are loaded the plex is arranged once with the room each of them measured, and
 * it moves to that arrangement; the nodes it does not show are unmounted. Until then the frame stays as it is, and the
 * first one is empty, so no node is placed by a layout that the widgets change.
 * A change in the room of the widgets afterwards arranges once for each frame in which it changed, with the same
 * nodes shown, and moves the frame only when a node moved by more than a pixel.
 */
export function usePlexTransition(
  graph: () => PlexGraph,
  input: () => ArrangeInput | undefined,
  options: PlexTransitionOptions,
): PlexTransition {
  const {
    getDuration,
    clock = browserClock,
    isReady = () => true,
    isActive = () => true,
    hasWidgets = () => false,
  } = options
  const mover = createFrameMover({ getDuration, clock, getOptions: () => input()?.options })
  const leftOut = createLeftOut(graph)
  /** The nodes the window holds without any widget, whose widgets are measured, for the current graph and input. */
  let candidates:
    { readonly nodes: readonly PlacedNode[]; readonly ids: ReadonlySet<string> } | undefined
  /** The nodes the current graph and input are shown with, once they are arranged. */
  let shown: ReadonlySet<string> | undefined
  const held = shallowRef<readonly string[]>([])
  const gate = createFrameGate(clock)
  /** The room of the shown nodes when they were arranged, to see whether a new room changes any of them. */
  let arrangedRooms: string | undefined

  const holdCandidates = (given: ArrangeInput) => {
    if (hasWidgets()) candidates ??= getCandidates(graph(), given)
    held.value = candidates?.nodes.map((node) => node.id) ?? []
    if (isReady(held.value)) return true
    mover.waiting.value = mover.getNotInFrame(candidates?.nodes ?? [])
    return false
  }

  const arrangeWhenReady = () => {
    gate.cancel()
    if (!isActive()) return
    const given = input() ?? {}
    if (!shown && !holdCandidates(given)) return
    const to = arrangePlex(graph(), {
      ...given,
      room: leftOut.apply(given.room),
      only: candidates?.ids,
      keep: shown,
    })
    const ids = new Set(to.nodes.map((node) => node.id))
    const isStill = shown !== undefined && mover.isAimedAt(to)
    if (!shown) leftOut.keep(ids, given.room)
    shown = ids
    arrangedRooms = serializeRooms(graph(), shown, given.room)
    held.value = [...ids]
    mover.waiting.value = mover.getNotInFrame(to.nodes)
    if (!isStill) mover.run(to)
  }

  const arrangeAgain = () => {
    candidates = undefined
    shown = undefined
    arrangedRooms = undefined
    leftOut.clear()
    arrangeWhenReady()
  }

  const arrangeInFrame = () => {
    if (gate.isPending() || !isReady(held.value)) return
    if (serializeRooms(graph(), shown, input()?.room) === arrangedRooms) return
    gate.schedule(arrangeWhenReady)
  }

  arrangeAgain()
  // One watcher for the graph and the input, so a change of them in one tick arranges once.
  watch([() => graph(), isActive, ...getInputSources(input)], arrangeAgain)
  // The widgets being loaded is what arranges the plex that waited for them.
  watch(
    () => isReady(held.value),
    (isOpen) => {
      if (isOpen) arrangeWhenReady()
    },
  )
  watch(() => input()?.room, arrangeInFrame)
  onScopeDispose(() => {
    gate.cancel()
    mover.stop()
  })

  return { frame: mover.frame, waiting: mover.waiting, isMoving: mover.isMoving }
}

function getInputSources(input: () => ArrangeInput | undefined) {
  return [
    () => input()?.placement,
    () => input()?.options?.viewport?.width,
    () => input()?.options?.viewport?.height,
    () => input()?.options?.margin,
    () => input()?.options?.maxPerCluster,
    () => input()?.options?.minWidth,
    () => input()?.options?.gap,
    () => input()?.options?.lineGap,
    () => input()?.options?.focusGap,
    () => input()?.options?.room,
    () => input()?.options?.focusScale,
    () => input()?.options?.routing?.curvature,
    () => input()?.options?.nodeSize?.width,
    () => input()?.options?.nodeSize?.height,
    () => input()?.options?.focusSize?.width,
    () => input()?.options?.focusSize?.height,
    () => input()?.measure,
    () => input()?.measureLabel,
    () => input()?.labelType,
  ]
}
