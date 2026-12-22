import type React from 'react'
import { interpolate } from 'remotion'

interface TouchProps {
  /** The middle of the touch in the screen around it, in percent. */
  readonly x: string
  readonly y: string
  /** The frames the finger comes down and goes up at. */
  readonly from: number
  readonly to: number
  readonly frame: number
}

const SIZE = 62
const PRESSING = 8

/** A finger on a phone screen. */
export const Touch: React.FC<TouchProps> = ({ x, y, from, to, frame }) => {
  const pressed = interpolate(frame, [from - PRESSING, from, to, to + PRESSING], [0, 1, 1, 0], {
    extrapolateLeft: 'clamp',
    extrapolateRight: 'clamp',
  })
  return (
    <div
      style={{
        position: 'absolute',
        left: x,
        top: y,
        width: SIZE,
        height: SIZE,
        borderRadius: '50%',
        backgroundColor: 'rgba(34, 30, 27, 0.18)',
        border: '2px solid rgba(255, 255, 255, 0.75)',
        boxSizing: 'border-box',
        opacity: pressed,
        transform: `translate(-50%, -50%) scale(${1.4 - pressed * 0.4})`,
      }}
    />
  )
}
