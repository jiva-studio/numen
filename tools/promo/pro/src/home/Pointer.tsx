import type React from 'react'
import { interpolate } from 'remotion'

export interface PointerTrack {
  /** The time in milliseconds and the place in the pixels of the recording. */
  readonly points: readonly (readonly number[])[]
  readonly clicks: readonly number[]
}

const CLAMP = { extrapolateLeft: 'clamp', extrapolateRight: 'clamp' } as const

/** Where the pointer is at the time of the recording, in its pixels. */
export const getPointerPlace = (track: PointerTrack, time: number): { x: number; y: number } => {
  const times = track.points.map(([at = 0]) => at)
  return {
    x: interpolate(time, times, track.points.map(([, x = 0]) => x), CLAMP),
    y: interpolate(time, times, track.points.map(([, , y = 0]) => y), CLAMP),
  }
}

interface PointerProps {
  readonly x: number
  readonly y: number
  /** The frames since the last click, negative before the first one. */
  readonly sinceClick: number
  readonly opacity: number
}

/** The mouse pointer with a ring that spreads from a click. */
export const Pointer: React.FC<PointerProps> = ({ x, y, sinceClick, opacity }) => {
  const press = interpolate(sinceClick, [-5, 0, 9], [0, 1, 0], CLAMP)
  const ring = interpolate(sinceClick, [0, 26], [0, 1], CLAMP)
  return (
    <div style={{ position: 'absolute', left: x, top: y, opacity }}>
      {sinceClick >= 0 && ring < 1 && (
        <div
          style={{
            position: 'absolute',
            width: 84,
            height: 84,
            margin: -42,
            boxSizing: 'border-box',
            borderRadius: '50%',
            border: '3px solid #A85424',
            opacity: (1 - ring) * 0.7,
            transform: `scale(${0.25 + ring * 0.75})`,
          }}
        />
      )}
      <svg
        width={40}
        height={52}
        viewBox="0 0 20 26"
        aria-hidden="true"
        style={{
          position: 'absolute',
          left: -4,
          top: -4,
          transformOrigin: '4px 4px',
          transform: `scale(${1 - press * 0.14})`,
          filter: 'drop-shadow(0 4px 6px rgba(34, 30, 27, 0.32))',
        }}
      >
        <path
          d="M2 2 L2 19.5 L6.3 15.6 L9.1 22.2 L12.2 20.9 L9.5 14.5 L15.2 14.2 Z"
          fill="#191715"
          stroke="#FFFFFF"
          strokeWidth={1.5}
          strokeLinejoin="round"
        />
      </svg>
    </div>
  )
}
