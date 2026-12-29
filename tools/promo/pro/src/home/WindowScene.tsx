import type React from 'react'
import { AbsoluteFill, interpolate, spring, useCurrentFrame, useVideoConfig } from 'remotion'
import { FONTS } from '../theme'
import { Headline } from './Headline'
import {
  Piece,
  RECORDING,
  getPointerShown,
  getSinceClick,
  getTime,
  type WindowSpec,
  type Rect,
} from './PanelScene'
import { Pointer, getPointerPlace } from './Pointer'

const PLACE = { x: 240, y: 216, width: 1440, height: 810 }
export const PLEX_PLACE = { x: 208, y: 208, width: 1504, height: 846 }

interface WindowSceneProps {
  readonly spec: WindowSpec & {
    readonly place?: Rect
    readonly hasPrevious?: boolean
    readonly hasNext?: boolean
    readonly pointerStart?: { readonly x: number; readonly y: number }
    readonly pointerFrom?: number
    readonly hidePointer?: readonly (readonly [number, number])[]
  }
}

/** The whole window, in which the recording plays. */
export const WindowScene: React.FC<WindowSceneProps> = ({ spec }) => {
  const { video, track, times, frames } = spec
  const place = spec.place ?? PLACE
  const frame = useCurrentFrame()
  const { fps } = useVideoConfig()
  const time = getTime(times, frame)
  const intro = spec.hasPrevious ? 1 : spring({ frame: frame - 4, fps, config: { damping: 20, stiffness: 95 } })
  const exit = spec.hasNext ? 1 : interpolate(frame, [frames - 18, frames], [1, 0], {
    extrapolateLeft: 'clamp',
    extrapolateRight: 'clamp',
  })
  const pointer = getPointerPlace(track, time)
  const progress = interpolate(frame, [0, 40], [0, 1], { extrapolateRight: 'clamp' })
  const start = spec.pointerStart ?? pointer
  const x = start.x + (pointer.x - start.x) * progress
  const y = start.y + (pointer.y - start.y) * progress
  const isTyping = spec.hidePointer?.some(([start, end]) => time >= start && time < end)
  const opacity = spec.hasPrevious ? 1 : getPointerShown(spec, frame, spec.pointerFrom)
  const scale = place.width / RECORDING.width
  return (
    <AbsoluteFill style={{ opacity: exit, fontFamily: FONTS.sans }}>
      <Headline label={spec.label} text={spec.headline} shown={intro} />
      <div style={{ opacity: intro, transform: `translateY(${(1 - intro) * 44}px)` }}>
        <Piece
          video={video}
          source={{ x: 0, y: 0, ...RECORDING }}
          place={place}
          time={time}
          raised={1}
        />
        <Pointer
          x={place.x + x * scale}
          y={place.y + y * scale}
          sinceClick={getSinceClick(spec, frame)}
          opacity={isTyping ? 0 : opacity}
        />
      </div>
    </AbsoluteFill>
  )
}
