import type React from 'react'
import { AbsoluteFill, useCurrentFrame, useVideoConfig } from 'remotion'
import { COLORS } from '../theme'

/** Continuous warm editorial canvas with subtle drifting ambient light and dot grid. */
export const Backdrop: React.FC = () => {
  const frame = useCurrentFrame()
  const { durationInFrames } = useVideoConfig()
  const t = (frame / durationInFrames) * Math.PI * 2

  const x1 = 18 + Math.sin(t * 0.7) * 8
  const y1 = 22 + Math.cos(t * 0.5) * 7
  const x2 = 82 + Math.cos(t * 0.6) * 9
  const y2 = 76 + Math.sin(t * 0.8) * 8

  return (
    <AbsoluteFill
      style={{
        backgroundColor: COLORS.paper,
        overflow: 'hidden',
      }}
    >
      {/* Subtle drifting terracotta & warm sand light washes */}
      <div
        style={{
          position: 'absolute',
          inset: 0,
          background: [
            `radial-gradient(900px 700px at ${x1}% ${y1}%, rgba(168, 84, 36, 0.085), transparent 68%)`,
            `radial-gradient(960px 760px at ${x2}% ${y2}%, rgba(196, 154, 108, 0.11), transparent 70%)`,
          ].join(', '),
        }}
      />

      {/* Editorial dot grid */}
      <div
        style={{
          position: 'absolute',
          inset: 0,
          backgroundImage: `radial-gradient(${COLORS.dot} 1.5px, transparent 1.5px)`,
          backgroundSize: '32px 32px',
          opacity: 0.9,
        }}
      />
    </AbsoluteFill>
  )
}
