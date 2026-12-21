/**
 * Where a tooltip goes. Raised by the pointer, it starts just below the tip of the pointer, at the
 * same x, the way a tooltip of the system does. Raised by keyboard focus, it is centred under the
 * element. Either way it goes above where the bottom has no free space, and is clamped inside the
 * edges.
 */
import { getAdjacentPlace, type Box } from '@/shared/lib/dom/place'
import type { Position, Size } from '@/shared/lib/math/geometry'

/** How far below the tip of the pointer a tooltip starts, clear of the arrow drawn under the tip. */
export const POINTER_CLEARANCE = 16

/** What a tooltip is placed against: the tip of the pointer, or the box of a focused element. */
export type TooltipAnchor = Box | Position

export interface TooltipPlacement {
  readonly at: TooltipAnchor
  readonly size: Size
  readonly room: Size
  readonly margin: number
  readonly gap: number
}

export const isBox = (at: TooltipAnchor): at is Box => 'width' in at

export function getTooltipPosition(placement: TooltipPlacement): Position {
  return isBox(placement.at)
    ? getBelowBoxPosition(placement, placement.at)
    : getBelowPointerPosition(placement, placement.at)
}

function getBelowPointerPosition(
  { size, room, margin, gap }: TooltipPlacement,
  pointer: Position,
): Position {
  const below = pointer.y + POINTER_CLEARANCE
  const above = pointer.y - gap - size.height
  const y = below + size.height + margin <= room.height || above < margin ? below : above
  return {
    x: clamp(pointer.x, size.width, room.width, margin),
    y: clamp(y, size.height, room.height, margin),
  }
}

function getBelowBoxPosition({ size, room, margin, gap }: TooltipPlacement, box: Box): Position {
  return {
    x: clamp(box.x + (box.width - size.width) / 2, size.width, room.width, margin),
    y: getAdjacentPlace({
      from: box.y,
      to: box.y + box.height,
      size: size.height,
      room: room.height,
      margin,
      gap,
    }),
  }
}

function clamp(start: number, size: number, room: number, margin: number): number {
  return Math.max(margin, Math.min(start, room - size - margin))
}
