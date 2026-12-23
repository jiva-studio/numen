/**
 * Where the quick link popover is placed: at the point it was asked for, moved only as far as its frame
 * needs to be visible. Every rectangle is in the coordinates of the page.
 */
export interface Rect {
  readonly left: number
  readonly top: number
  readonly width: number
  readonly height: number
}

export interface VisibleAreaOptions {
  readonly container: Rect
  readonly viewport: Rect
  readonly footRoom: number
}

/** The part of the container the viewport shows, above the controls floating at its foot. */
export function getVisibleArea({ container, viewport, footRoom }: VisibleAreaOptions): Rect {
  const left = Math.max(container.left, viewport.left)
  const top = Math.max(container.top, viewport.top)
  const right = Math.min(container.left + container.width, viewport.left + viewport.width)
  const bottom = Math.min(container.top + container.height, viewport.top + viewport.height)
  return {
    left,
    top,
    width: Math.max(0, right - left),
    height: Math.max(0, bottom - footRoom - top),
  }
}

/** The shift that brings the frame inside the area; a frame larger than the area starts at its left or top edge. */
export function getShiftIntoArea(frame: Rect, area: Rect): { x: number; y: number } {
  return {
    x: getShift({ start: frame.left, size: frame.width }, { start: area.left, size: area.width }),
    y: getShift({ start: frame.top, size: frame.height }, { start: area.top, size: area.height }),
  }
}

interface Span {
  readonly start: number
  readonly size: number
}

function getShift(span: Span, room: Span): number {
  const lastStart = room.start + room.size - span.size
  return Math.max(room.start, Math.min(span.start, lastStart)) - span.start
}
