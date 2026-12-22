import type React from 'react'
import { spring, useCurrentFrame, useVideoConfig } from 'remotion'
import { Accent, Caption } from '../components/Caption'
import { Screen } from '../components/Screen'
import { Stage } from '../components/Stage'
import { COLORS, FONTS } from '../theme'

/** Bytes that mean nothing, the same in every render. */
const SEALED = Array.from({ length: 13 }, (_, row) =>
  Array.from({ length: 7 }, (_, column) =>
    ((row * 97 + column * 61 + row * column * 29 + 43) % 256).toString(16).padStart(2, '0'),
  ).join(' '),
)

const Sealed: React.FC = () => {
  const frame = useCurrentFrame()
  const { fps } = useVideoConfig()
  const enter = spring({ frame: frame - 30, fps, config: { damping: 22 } })
  return (
    <div style={{ width: 330, textAlign: 'center', opacity: enter }}>
      <div
        style={{
          fontFamily: FONTS.sans,
          fontSize: 30,
          fontWeight: 650,
          letterSpacing: '-0.02em',
          color: COLORS.ink,
          marginBottom: 26,
        }}
      >
        On our server
      </div>
      <div
        style={{
          fontFamily: FONTS.mono,
          fontSize: 25,
          lineHeight: 1.6,
          whiteSpace: 'pre',
          color: COLORS.terracotta,
        }}
      >
        {SEALED.join('\n')}
      </div>
    </div>
  )
}

/** The note readable on both devices, and what the sync server holds between them. */
export const Scene6Encrypted: React.FC = () => (
  <Stage direction="column" gap={56}>
    <Caption>
      Sync is end-to-end encrypted. <Accent>Our server can’t read it.</Accent>
    </Caption>
    <div style={{ display: 'flex', alignItems: 'center', gap: 44 }}>
      <Screen name="phone-note" device="phone" width={374} />
      <Sealed />
      <Screen name="mac-entropy-changed" device="window" width={1010} delay={50} />
    </div>
  </Stage>
)
