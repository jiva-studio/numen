import { ref, shallowRef } from 'vue'
import type { PlacedNode } from '../../lib/layout/node'
import { easeOut, interpolatePlex, type ArrangeInput } from '../../lib/layout/arrange'
import { isFrameMoved, type PlexFrame } from '../../lib/layout/frame'
import type { Clock } from '@numen/ui'

const EMPTY_FRAME: PlexFrame = {
  nodes: [],
  edges: [],
  extent: { minX: 0, minY: 0, maxX: 0, maxY: 0 },
  overflow: {},
}

export interface FrameMoverOptions {
  readonly getDuration: () => number
  readonly clock: Clock
  readonly getOptions: () => ArrangeInput['options'] | undefined
}

interface StepContext {
  readonly from: PlexFrame
  readonly to: PlexFrame
  readonly ms: number
  readonly clock: Clock
  readonly getOptions: () => ArrangeInput['options'] | undefined
  readonly onFrame: (frame: PlexFrame) => void
  readonly onDone: () => void
  readonly onNext: (handle: number) => void
}

function startTransition(context: StepContext): number {
  let started: number | null = null

  const step = (now: number) => {
    started ??= now
    const t = Math.min(1, (now - started) / context.ms)
    const options = context.getOptions()
    context.onFrame(
      interpolatePlex(
        context.from,
        context.to,
        options ? { progress: easeOut(t), ...options } : easeOut(t),
      ),
    )
    if (t < 1) {
      context.onNext(context.clock.schedule(step))
    } else {
      context.onDone()
    }
  }

  return context.clock.schedule(step)
}

/**
 * The frame that is drawn and its movement towards the next one. One arriving mid-movement re-aims from
 * wherever the frame has got to. `waiting` holds the nodes of the next arrangement that the frame does not hold yet.
 */
export function createFrameMover(options: FrameMoverOptions) {
  const { getDuration, clock, getOptions } = options
  const frame = shallowRef<PlexFrame>(EMPTY_FRAME)
  const waiting = shallowRef<readonly PlacedNode[]>([])
  const isMoving = ref(false)
  let handle: number | null = null
  let target: PlexFrame | undefined

  function stop(): void {
    if (handle !== null) clock.cancel(handle)
    handle = null
    isMoving.value = false
  }

  /** A node leaves `waiting` once the frame holds it, not before, so its widgets are not mounted twice. */
  function setFrame(next: PlexFrame): void {
    frame.value = next
    if (waiting.value.length === 0) return
    const held = new Set(next.nodes.map((node) => node.id))
    const rest = waiting.value.filter((node) => !held.has(node.id))
    if (rest.length < waiting.value.length) waiting.value = rest
  }

  function run(to: PlexFrame): void {
    stop()
    target = to
    const ms = getDuration()
    if (ms <= 0 || frame.value.nodes.length === 0) {
      setFrame(to)
      return
    }
    isMoving.value = true
    handle = startTransition({
      from: frame.value,
      to,
      ms,
      clock,
      getOptions,
      onFrame: setFrame,
      onDone: () => {
        handle = null
        isMoving.value = false
      },
      onNext: (next) => {
        handle = next
      },
    })
  }

  return {
    frame,
    waiting,
    isMoving,
    run,
    stop,
    isAimedAt: (to: PlexFrame): boolean => target !== undefined && !isFrameMoved(target, to),
    getNotInFrame: (nodes: readonly PlacedNode[]): readonly PlacedNode[] => {
      const inFrame = new Set(frame.value.nodes.map((node) => node.id))
      return nodes.filter((node) => !inFrame.has(node.id))
    },
  }
}
