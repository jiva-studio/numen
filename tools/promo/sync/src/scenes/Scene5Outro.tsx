import type React from 'react'
import {
  AbsoluteFill,
  interpolate,
  spring,
  useCurrentFrame,
  useVideoConfig,
} from 'remotion'
import { COLORS, FONTS } from '../theme'
import { NumenLogo } from '../components/NumenLogo'

/**
 * Scene 5 (40.0s - 45.0s / 300 frames):
 * Matches main Numen promo outro: official vector logo + expanding circular terracotta ring +
 * "Numen Sync" + "Your knowledge, everywhere — and only yours." + clean monospace "numen.md/sync".
 */
export const Scene5Outro: React.FC = () => {
  const frame = useCurrentFrame()
  const { fps } = useVideoConfig()

  const logoIn = spring({ frame: frame - 8, fps, config: { damping: 14, stiffness: 110 } })
  const titleIn = spring({ frame: frame - 26, fps, config: { damping: 18, stiffness: 120 } })
  const subIn = spring({ frame: frame - 42, fps, config: { damping: 18, stiffness: 120 } })
  const urlIn = spring({ frame: frame - 60, fps, config: { damping: 18, stiffness: 120 } })

  const ringProgress = interpolate(frame, [16, 125], [0, 1], {
    extrapolateLeft: 'clamp',
    extrapolateRight: 'clamp',
  })

  return (
    <AbsoluteFill
      style={{
        display: 'flex',
        flexDirection: 'column',
        alignItems: 'center',
        justifyContent: 'center',
        fontFamily: FONTS.sans,
      }}
    >
      <div
        style={{
          transform: `scale(${0.8 + logoIn * 0.2})`,
          opacity: logoIn,
          marginBottom: 34,
        }}
      >
        <NumenLogo size={140} ringProgress={ringProgress} />
      </div>

      <h1
        style={{
          fontSize: 82,
          fontWeight: 700,
          letterSpacing: '-0.035em',
          color: COLORS.ink,
          margin: 0,
          lineHeight: 1.05,
          opacity: titleIn,
          transform: `translateY(${(1 - titleIn) * 20}px)`,
        }}
      >
        Numen <span style={{ color: COLORS.terracotta }}>Sync</span>
      </h1>

      <p
        style={{
          fontSize: 32,
          fontWeight: 500,
          color: COLORS.inkSoft,
          margin: '20px 0 0 0',
          letterSpacing: '-0.015em',
          opacity: subIn,
          transform: `translateY(${(1 - subIn) * 18}px)`,
        }}
      >
        Your knowledge, everywhere — and{' '}
        <span style={{ color: COLORS.terracotta, fontWeight: 700 }}>only yours.</span>
      </p>

      <div
        style={{
          marginTop: 48,
          fontFamily: FONTS.mono,
          fontSize: 22,
          fontWeight: 500,
          color: COLORS.inkMuted,
          letterSpacing: '0.04em',
          opacity: urlIn,
          transform: `translateY(${(1 - urlIn) * 14}px)`,
        }}
      >
        numen.md/sync
      </div>
    </AbsoluteFill>
  )
}
