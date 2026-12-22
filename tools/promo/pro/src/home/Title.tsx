import type React from 'react'
import { interpolate, spring, useVideoConfig } from 'remotion'
import { NumenLogo } from '../components/NumenLogo'
import { COLORS, FONTS } from '../theme'

interface TitleProps {
  /** The frame since the title began. */
  readonly frame: number
  readonly line: string
  readonly address?: string
}

/** The logo with the name of the product and a line under it. */
export const Title: React.FC<TitleProps> = ({ frame, line, address }) => {
  const { fps } = useVideoConfig()
  const enter = (from: number) =>
    spring({ frame: frame - from, fps, config: { damping: 17, stiffness: 115 } })
  const ringProgress = interpolate(frame, [10, 110], [0, 1], {
    extrapolateLeft: 'clamp',
    extrapolateRight: 'clamp',
  })
  const logo = enter(0)
  const name = enter(12)
  const under = enter(24)
  return (
    <div
      style={{
        position: 'absolute',
        inset: 0,
        display: 'flex',
        flexDirection: 'column',
        alignItems: 'center',
        justifyContent: 'center',
        fontFamily: FONTS.sans,
        color: COLORS.ink,
      }}
    >
      <div style={{ marginBottom: 42, opacity: logo, transform: `scale(${0.8 + logo * 0.2})` }}>
        <NumenLogo size={220} ringProgress={ringProgress} />
      </div>
      <div
        style={{
          fontSize: 124,
          fontWeight: 700,
          letterSpacing: '-0.035em',
          lineHeight: 1.05,
          opacity: name,
          transform: `translateY(${(1 - name) * 20}px)`,
        }}
      >
        Numen
      </div>
      <div
        style={{
          marginTop: 20,
          fontSize: 42,
          fontWeight: 500,
          letterSpacing: '-0.015em',
          color: COLORS.inkSoft,
          opacity: under,
          transform: `translateY(${(1 - under) * 18}px)`,
        }}
      >
        {line}
      </div>
      {address !== undefined && (
        <div
          style={{
            marginTop: 48,
            fontFamily: FONTS.mono,
            fontSize: 30,
            fontWeight: 500,
            letterSpacing: '0.04em',
            color: COLORS.inkSoft,
            opacity: enter(42),
          }}
        >
          {address}
        </div>
      )}
    </div>
  )
}
