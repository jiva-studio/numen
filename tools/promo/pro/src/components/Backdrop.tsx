import type React from 'react'
import { AbsoluteFill, interpolate, staticFile, useCurrentFrame, useVideoConfig } from 'remotion'

const PANES = Array.from({ length: 12 }, (_, index) => index)

/** Paper in the light of a window, which moves over it as slowly as the sun. */
export const Backdrop: React.FC = () => {
  const frame = useCurrentFrame()
  const { durationInFrames } = useVideoConfig()
  const passed = frame / durationInFrames
  const x = interpolate(passed, [0, 1], [-60, 200])
  const slant = interpolate(passed, [0, 1], [-27, -20])

  return (
    <AbsoluteFill
      style={{ background: 'linear-gradient(115deg, #EFE7DA, #E7DBC9)', overflow: 'hidden' }}
    >
      <div
        style={{
          position: 'absolute',
          left: 0,
          top: -300,
          display: 'grid',
          gridTemplateColumns: 'repeat(3, 560px)',
          gridAutoRows: 440,
          gap: 34,
          transform: `translateX(${x}px) skewX(${slant}deg) rotate(7deg)`,
          filter: 'blur(18px)',
          opacity: 0.86,
        }}
      >
        {PANES.map((pane) => (
          <div key={pane} style={{ backgroundColor: '#FFFAEF' }} />
        ))}
      </div>
      <AbsoluteFill
        style={{ backgroundImage: `url(${staticFile('paper.png')})`, backgroundSize: '512px 512px' }}
      />
    </AbsoluteFill>
  )
}
