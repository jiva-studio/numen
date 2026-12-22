import type React from 'react'
import { ChapterPill } from '../components/ChapterPill'
import { COLORS } from '../theme'

interface HeadlineProps {
  readonly label: string
  readonly text: string
  /** How far it has come in, from 0 to 1. */
  readonly shown: number
}

/** The name of the scene and what it is about, over the pictures. */
export const Headline: React.FC<HeadlineProps> = ({ label, text, shown }) => (
  <div
    style={{
      position: 'absolute',
      top: 56,
      left: 0,
      right: 0,
      display: 'flex',
      flexDirection: 'column',
      alignItems: 'center',
      gap: 16,
      opacity: shown,
      transform: `translateY(${(1 - shown) * 16}px)`,
    }}
  >
    <ChapterPill label={label} />
    <div style={{ fontSize: 52, fontWeight: 700, letterSpacing: '-0.03em', color: COLORS.ink }}>
      {text}
    </div>
  </div>
)
