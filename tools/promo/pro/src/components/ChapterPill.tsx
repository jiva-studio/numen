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
      backgroundColor: COLORS.paperCard,
      boxShadow: '0 4px 14px rgba(42, 52, 40, 0.10)',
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
