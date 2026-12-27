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
    readonly isPointerExternal?: boolean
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
  const isTyping = spec.hidePointer?.some(([start, end]) => time >= start && time < end)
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
          x={place.x + pointer.x * scale}
          y={place.y + pointer.y * scale}
          sinceClick={getSinceClick(spec, frame)}
          opacity={spec.isPointerExternal || isTyping ? 0 : spec.hasPrevious ? 1 : getPointerShown(spec, frame)}
        />
      </div>
    </AbsoluteFill>
  )
}
