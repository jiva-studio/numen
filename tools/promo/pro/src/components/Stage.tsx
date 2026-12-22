import type React from 'react'
import { AbsoluteFill, interpolate, useCurrentFrame, useVideoConfig } from 'remotion'

interface StageProps {
  readonly children: React.ReactNode
  readonly direction?: 'row' | 'column'
  readonly gap: number
}

/** The frame of a scene: its parts centred in a row or a column, faded out over the last frames. */
export const Stage: React.FC<StageProps> = ({ children, direction = 'row', gap }) => {
  const frame = useCurrentFrame()
  const { durationInFrames } = useVideoConfig()
  const opacity = interpolate(frame, [durationInFrames - 18, durationInFrames], [1, 0], {
    extrapolateLeft: 'clamp',
  })
  return (
    <AbsoluteFill
      style={{
        flexDirection: direction,
        alignItems: 'center',
        justifyContent: 'center',
        gap,
        opacity,
      }}
    >
      {children}
    </AbsoluteFill>
  )
}
