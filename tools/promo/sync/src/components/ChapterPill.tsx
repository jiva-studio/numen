import type React from 'react'
import { COLORS, FONTS } from '../theme'

interface ChapterPillProps {
  label: string
  opacity?: number
  translateY?: number
}

export const ChapterPill: React.FC<ChapterPillProps> = ({
  label,
  opacity = 1,
  translateY = 0,
}) => (
  <div
    style={{
      display: 'inline-flex',
      alignItems: 'center',
      gap: 10,
      padding: '10px 22px',
      borderRadius: 999,
      backgroundColor: COLORS.terracottaSoft,
      border: '1px solid rgba(168, 84, 36, 0.22)',
      color: COLORS.terracotta,
      fontFamily: FONTS.sans,
      fontSize: 18,
      fontWeight: 700,
      letterSpacing: '0.12em',
      textTransform: 'uppercase',
      opacity,
      transform: `translateY(${translateY}px)`,
    }}
  >
    {label}
  </div>
)
