import type React from 'react'
import { spring, useCurrentFrame, useVideoConfig } from 'remotion'
import { COLORS, FONTS } from '../theme'

interface CaptionProps {
  readonly children: React.ReactNode
  readonly size?: number
  readonly delay?: number
  readonly align?: 'left' | 'center'
}

/** The large words of a scene. */
export const Caption: React.FC<CaptionProps> = ({
  children,
  size = 60,
  delay = 6,
  align = 'center',
}) => {
  const frame = useCurrentFrame()
  const { fps } = useVideoConfig()
  const enter = spring({ frame: frame - delay, fps, config: { damping: 20, stiffness: 120 } })
  return (
    <div
      style={{
        fontFamily: FONTS.sans,
        fontSize: size,
        fontWeight: 700,
        letterSpacing: '-0.03em',
        lineHeight: 1.12,
        color: COLORS.ink,
        textAlign: align,
        opacity: enter,
        transform: `translateY(${(1 - enter) * 18}px)`,
      }}
    >
      {children}
    </div>
  )
}

export const Accent: React.FC<{ readonly children: React.ReactNode }> = ({ children }) => (
  <span style={{ color: COLORS.terracotta }}>{children}</span>
)
