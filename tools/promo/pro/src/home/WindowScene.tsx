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
} from './PanelScene'
import { Pointer, getPointerPlace } from './Pointer'

const PLACE = { x: 240, y: 216, width: 1440, height: 810 }

/** The whole window, in which the recording plays. */
export const WindowScene: React.FC<{ readonly spec: WindowSpec }> = ({ spec }) => {
  const { video, track, times, frames } = spec
  const frame = useCurrentFrame()
  const { fps } = useVideoConfig()
  const time = getTime(times, frame)
  const intro = spring({ frame: frame - 4, fps, config: { damping: 20, stiffness: 95 } })
  const exit = interpolate(frame, [frames - 18, frames], [1, 0], {
    extrapolateLeft: 'clamp',
    extrapolateRight: 'clamp',
  })
  const pointer = getPointerPlace(track, time)
  const scale = PLACE.width / RECORDING.width
  return (
    <AbsoluteFill style={{ opacity: exit, fontFamily: FONTS.sans }}>
      <Headline label={spec.label} text={spec.headline} shown={intro} />
      <div style={{ opacity: intro, transform: `translateY(${(1 - intro) * 44}px)` }}>
        <Piece
          video={video}
          source={{ x: 0, y: 0, ...RECORDING }}
          place={PLACE}
          time={time}
          raised={1}
        />
        <Pointer
          x={PLACE.x + pointer.x * scale}
          y={PLACE.y + pointer.y * scale}
          sinceClick={getSinceClick(spec, frame)}
          opacity={getPointerShown(spec, frame)}
        />
      </div>
    </AbsoluteFill>
  )
}
