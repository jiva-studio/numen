/**
 * The position of the quick link popover in its container, kept visible while the container, the frame or
 * the visual viewport changes size.
 */
import { measureLength, measureRect, measureWindow, win } from '@numen/ui'
import { onMounted, onScopeDispose, ref, watch, type Ref } from 'vue'
import { getShiftIntoArea, getVisibleArea, type Rect } from '../lib/quickLinkPlacement'

const FOOT_ROOM = '--numen-float-above'

interface Point {
  readonly x: number
  readonly y: number
}

export interface QuickLinkPositionOptions {
  readonly popover: Readonly<Ref<HTMLElement | null>>
  readonly getFrame: () => HTMLElement | undefined
  readonly getAnchor: () => Point
}

function measureViewport(): Rect {
  const viewport = win.visualViewport
  if (!viewport) return { left: 0, top: 0, ...measureWindow() }
  return {
    left: viewport.offsetLeft,
    top: viewport.offsetTop,
    width: viewport.width,
    height: viewport.height,
  }
}

function getFrameAtAnchor(
  rects: { popover: Rect; frame: Rect; container: Rect },
  anchor: Point,
): Rect {
  const { popover, frame, container } = rects
  return {
    left: container.left + anchor.x + frame.left - popover.left,
    top: container.top + anchor.y + frame.top - popover.top,
    width: frame.width,
    height: frame.height,
  }
}

export function useQuickLinkPosition(options: QuickLinkPositionOptions): Readonly<Ref<Point>> {
  const { popover, getFrame, getAnchor } = options
  const position = ref<Point>(getAnchor())

  const getPosition = (): Point => {
    const anchor = getAnchor()
    const element = popover.value
    const frame = measureRect(getFrame())
    const container = measureRect(element?.offsetParent)
    if (!element || !frame || !container?.height) return anchor
    const area = getVisibleArea({
      container,
      viewport: measureViewport(),
      footRoom: measureLength(element, FOOT_ROOM),
    })
    const rects = { popover: measureRect(element), frame, container }
    const shift = getShiftIntoArea(getFrameAtAnchor(rects, anchor), area)
    return { x: anchor.x + shift.x, y: anchor.y + shift.y }
  }

  const updatePosition = () => {
    position.value = getPosition()
  }

  let observer: ResizeObserver | null = null

  onMounted(() => {
    updatePosition()
    win.addEventListener('resize', updatePosition)
    win.visualViewport?.addEventListener('resize', updatePosition)
    win.visualViewport?.addEventListener('scroll', updatePosition)
    if (typeof ResizeObserver === 'undefined') return
    observer = new ResizeObserver(updatePosition)
    for (const element of [getFrame(), popover.value?.offsetParent]) {
      if (element) observer.observe(element)
    }
  })

  watch(getAnchor, updatePosition)

  onScopeDispose(() => {
    win.removeEventListener('resize', updatePosition)
    win.visualViewport?.removeEventListener('resize', updatePosition)
    win.visualViewport?.removeEventListener('scroll', updatePosition)
    observer?.disconnect()
  })

  return position
}
