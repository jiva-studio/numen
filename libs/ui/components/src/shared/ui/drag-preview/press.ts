import { onScopeDispose, shallowRef, type ShallowRef } from 'vue'
import type { Position } from '@/shared/lib/math/geometry'
import type { Clock } from '@/shared/lib/time/clock'

interface Drag<Item> {
  readonly item: Item
  readonly hasMoved: boolean
}

/** Callbacks and settings for a press-and-drag gesture. */
export interface Press<Item, At> {
  readonly getThreshold: () => number
  readonly getClock: () => Clock
  readonly getDropTargetAt: (item: Item, point: Position) => At | null
  readonly commit: (item: Item, target: At | null, point: Position) => void
  readonly isPositionTracked?: () => boolean
  readonly move?: (item: Item, point: Position) => void
  readonly begin?: (item: Item) => void
  readonly cancel?: (item: Item) => void
}

/** Reactive state and handlers for a press-and-drag gesture. */
export interface PressDragState<Item, At> {
  readonly dragging: ShallowRef<Drag<Item> | null>
  readonly at: ShallowRef<At | null>
  readonly position: ShallowRef<Position | null>
  readonly startPress: (item: Item, event: PointerEvent) => void
  readonly abort: () => void
}

interface Capture {
  readonly element: Element
  readonly pointer: number
}

function takeCapture(event: PointerEvent): Capture | null {
  const element = event.currentTarget ?? event.target
  if (!(element instanceof Element)) return null
  try {
    element.setPointerCapture(event.pointerId)
  } catch {
    return null
  }
  return { element, pointer: event.pointerId }
}

function releaseCapture(capture: Capture | null): void {
  if (capture?.element.hasPointerCapture(capture.pointer))
    capture.element.releasePointerCapture(capture.pointer)
}

/** Tracks a pointer press and starts a drag after the pointer moves past the threshold. */
export function usePressDrag<Item, At>(press: Press<Item, At>): PressDragState<Item, At> {
  const dragging = shallowRef<Drag<Item> | null>(null)
  const dropTarget = shallowRef<At | null>(null)
  const position = shallowRef<Position | null>(null)

  let start: Position
  let pointerId = 0
  let capture: Capture | null = null
  let clearing: number | null = null

  const detach = (): void => {
    window.removeEventListener('pointermove', drag)
    window.removeEventListener('pointerup', drop)
    window.removeEventListener('pointercancel', cancel)
    window.removeEventListener('keydown', escape)
    releaseCapture(capture)
    capture = null
  }

  function drag(event: PointerEvent): void {
    const target = dragging.value
    if (!target || event.pointerId !== pointerId) return

    const now: Position = { x: event.clientX, y: event.clientY }
    const hasMoved =
      target.hasMoved ||
      Math.abs(now.x - start.x) > press.getThreshold() ||
      Math.abs(now.y - start.y) > press.getThreshold()

    if (hasMoved !== target.hasMoved) dragging.value = { item: target.item, hasMoved }
    publish(target.item, hasMoved, now)

    if (hasMoved && !target.hasMoved) press.begin?.(target.item)
  }

  function publish(item: Item, hasMoved: boolean, now: Position): void {
    if (press.isPositionTracked?.() !== false) position.value = hasMoved ? now : null
    dropTarget.value = hasMoved ? press.getDropTargetAt(item, now) : null
    if (hasMoved) press.move?.(item, now)
  }

  function drop(event: PointerEvent): void {
    const target = dragging.value
    if (!target || event.pointerId !== pointerId) return
    const point: Position = { x: event.clientX, y: event.clientY }

    const landing = target.hasMoved ? press.getDropTargetAt(target.item, point) : null
    end()
    if (target.hasMoved) press.commit(target.item, landing, point)
  }

  function cancel(event: PointerEvent): void {
    if (event.pointerId === pointerId) abort()
  }

  function escape(event: KeyboardEvent): void {
    if (event.key === 'Escape') abort()
  }

  function abort(): void {
    const target = dragging.value
    if (!target) return

    end()
    if (target.hasMoved) press.cancel?.(target.item)
  }

  function end(): void {
    detach()
    dropTarget.value = null
    position.value = null
    clearing = press.getClock().schedule(() => {
      clearing = null
      dragging.value = null
    })
  }

  const startPress = (item: Item, event: PointerEvent): void => {
    if (clearing !== null) press.getClock().cancel(clearing)
    clearing = null
    start = { x: event.clientX, y: event.clientY }
    pointerId = event.pointerId
    dragging.value = { item, hasMoved: false }
    capture = takeCapture(event)
    window.addEventListener('pointermove', drag)
    window.addEventListener('pointerup', drop)
    window.addEventListener('pointercancel', cancel)
    window.addEventListener('keydown', escape)
  }

  onScopeDispose(() => {
    detach()
    dropTarget.value = null
    position.value = null
    dragging.value = null
  })

  return { dragging, at: dropTarget, position, startPress, abort }
}
