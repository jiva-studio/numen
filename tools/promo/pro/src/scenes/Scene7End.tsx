import type React from 'react'
import { spring, useCurrentFrame, useVideoConfig } from 'remotion'
import { Accent, Caption } from '../components/Caption'
import { NumenLogo } from '../components/NumenLogo'
import { Screen } from '../components/Screen'
import { Stage } from '../components/Stage'
import { COLORS, FONTS } from '../theme'

/** The name, what is in it, and the address, beside the app on both devices. */
export const Scene7End: React.FC = () => {
  const frame = useCurrentFrame()
  const { fps } = useVideoConfig()
  const logo = spring({ frame, fps, config: { damping: 16, stiffness: 110 } })
  return (
    <Stage direction="column" gap={52}>
      <div style={{ display: 'flex', alignItems: 'center', gap: 34, width: 1654 }}>
        <div style={{ opacity: logo }}>
          <NumenLogo size={136} />
        </div>
        <div style={{ flex: 1 }}>
          <Caption align="left" size={88}>
            Numen <Accent>Pro</Accent>
          </Caption>
          <div
            style={{
              marginTop: 6,
              fontFamily: FONTS.sans,
              fontSize: 36,
              fontWeight: 500,
              letterSpacing: '-0.02em',
              color: COLORS.inkSoft,
            }}
          >
            Sync and the agent
          </div>
        </div>
        <Caption size={72} delay={40}>
          numen.md/pro
        </Caption>
      </div>
      <div style={{ display: 'flex', alignItems: 'center', gap: 44 }}>
        <Screen name="mac-agent" device="window" width={1240} delay={10} />
        <Screen name="phone-answer" device="phone" width={370} delay={24} />
      </div>
    </Stage>
  )
}
