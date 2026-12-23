/**
 * The pointer. All event and screen-pixel handling is here; what a gesture
 * *means* is computed in `arrange/drop.ts`, as a value.
 */
import { win } from '@numen/ui'
import { computed, onScopeDispose, ref, type ComputedRef, type Ref } from 'vue'
import { resolveDrop, getRelationWithoutDirection, type Drop } from '../../lib/layout/arrange'
import type { PlexOptions } from '../../lib/layout/arrange'
import type { PlexFrame } from '../../lib/layout/frame'
import type { Position } from '../../lib/layout/node'
import type { PlexRelation } from '../../lib/plexGraph'

export interface Gesture {
  readonly from: Ref<string | null>
  readonly at: Ref<Position | null>
  readonly outcome: Ref<Drop | null>
}

export interface GestureHandlers {
  readonly begin: (from: string, event: PointerEvent) => void
  readonly ask: (from: string) => void
  readonly cancel: () => void
}

/**
 * Screen to plex coordinates.
 *
 * Uses the element's own transform matrix, so the result matches the scale the
 * element is rendered at.
 */
export function getPosition(svg: SVGSVGElement, event: PointerEvent): Position | null {
  const screen = svg.getScreenCTM?.()
  if (!screen) return null
  const m = screen.inverse()
  return {
    x: m.a * event.clientX + m.c * event.clientY + m.e,
    y: m.b * event.clientX + m.d * event.clientY + m.f,
  }
}

export interface PlexGestureDeps {
  readonly getFrame: () => PlexFrame
  readonly getOptions: () => PlexOptions
  readonly getRelations: () => readonly PlexRelation[]
  readonly getThreshold: () => number
  readonly commit: (drop: Drop) => void
}

interface GesturePoints {
  readonly from: Ref<string | null>
  readonly at: Ref<Position | null>
  readonly start: Ref<Position | null>
}

interface GestureListenerHandlers {
  readonly onMove: (event: PointerEvent) => void
  readonly onFinish: () => void
  readonly onCancel: () => void
  readonly onContextMenu: (event: MouseEvent) => void
}

function releasePointer(element: SVGSVGElement | null, pointerId: number | null): boolean {
  if (!element || pointerId === null) return false
  try {
    // Stryker disable next-line OptionalChaining: a missing method throws a TypeError, which the catch below absorbs
    element.releasePointerCapture?.(pointerId)
    return true
  } catch {
    return false
  }
}

function capturePointer(element: SVGSVGElement, pointerId: number): boolean {
  try {
    // Stryker disable next-line OptionalChaining: a missing method throws a TypeError, which the catch below absorbs
    element.setPointerCapture?.(pointerId)
    return true
  } catch {
    return false
  }
}

function listenGesture(pointerId: number, handlers: GestureListenerHandlers): () => void {
  const isMine = (event: PointerEvent) => event.pointerId === pointerId

  const onMove = (event: PointerEvent) => {
    if (isMine(event)) handlers.onMove(event)
  }
  const onUp = (up: PointerEvent) => {
    if (isMine(up)) handlers.onFinish()
  }
  const onLost = (event: PointerEvent) => {
    if (isMine(event)) handlers.onCancel()
  }
  const onKey = (key: KeyboardEvent) => {
    if (key.key === 'Escape') handlers.onCancel()
  }
  const onContextMenu = (event: MouseEvent) => handlers.onContextMenu(event)

  win.addEventListener('pointermove', onMove)
  win.addEventListener('pointerup', onUp)
  win.addEventListener('pointercancel', onLost)
  win.addEventListener('keydown', onKey)
  win.addEventListener('contextmenu', onContextMenu, true)

  return () => {
    win.removeEventListener('pointermove', onMove)
    win.removeEventListener('pointerup', onUp)
    win.removeEventListener('pointercancel', onLost)
    win.removeEventListener('keydown', onKey)
    win.removeEventListener('contextmenu', onContextMenu, true)
  }
}

function useGestureOutcome(points: GesturePoints, deps: PlexGestureDeps): ComputedRef<Drop | null> {
  return computed(() => {
    const source = points.from.value
    const now = points.at.value
    if (!source || !now) return null

    const began = points.start.value
    const travelled = !!began && Math.hypot(now.x - began.x, now.y - began.y) >= deps.getThreshold()
    if (!travelled) {
      const relation = getRelationWithoutDirection(deps.getRelations())
      return relation ? { kind: 'create', from: source, relation } : null
    }

    return resolveDrop({
      frame: deps.getFrame(),
      options: deps.getOptions(),
      from: source,
      point: now,
      relations: deps.getRelations(),
    })
  })
}

/**
 * Follow a drag from a node until it is released or cancelled.
 *
 * A click without movement is a gesture too: it adds one more child, the most
 * common action, and requiring a drag would make the handle unusable with a
 * trackpad or for anyone who cannot hold a button down.
 */
export function usePlexGesture(deps: PlexGestureDeps): Gesture & GestureHandlers {
  const surface = ref<SVGSVGElement | null>(null)
  const from = ref<string | null>(null)
  const pointerPosition = ref<Position | null>(null)
  const start = ref<Position | null>(null)
  const pointer = ref<number | null>(null)
  let detach: (() => void) | null = null

  const outcome = useGestureOutcome({ from, at: pointerPosition, start }, deps)

  const stop = () => {
    detach?.()
    detach = null
    releasePointer(surface.value, pointer.value)
    from.value = null
    pointerPosition.value = null
    start.value = null
    pointer.value = null
  }

  const begin = (source: string, event: PointerEvent) => {
    const element = (event.target as SVGElement | null)?.ownerSVGElement ?? null
    const began = element ? getPosition(element, event) : null
    if (!element || !began) return

    if (from.value !== null) stop()
    surface.value = element
    from.value = source
    start.value = began
    pointerPosition.value = began
    pointer.value = event.pointerId
    capturePointer(element, event.pointerId)

    detach = listenGesture(event.pointerId, {
      onMove: (e) => {
        // Stryker disable next-line ConditionalExpression: the surface is set before any listener that calls this is installed
        if (surface.value) pointerPosition.value = getPosition(surface.value, e)
      },
      onFinish: () => {
        const resolved = outcome.value
        stop()
        if (resolved) deps.commit(resolved)
      },
      onCancel: stop,
      onContextMenu: (e) => {
        e.preventDefault()
        // Android sends contextmenu for the long press that started the line.
        if (event.pointerType !== 'mouse') {
          e.stopPropagation()
          return
        }
        stop()
      },
    })
  }

  const ask = (source: string) => {
    const relation = getRelationWithoutDirection(deps.getRelations())
    if (relation) deps.commit({ kind: 'create', from: source, relation })
  }

  onScopeDispose(stop)

  return { from, at: pointerPosition, outcome, begin, ask, cancel: stop }
}
