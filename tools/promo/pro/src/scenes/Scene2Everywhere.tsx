import type React from 'react'
import { Accent, Caption } from '../components/Caption'
import { Screen } from '../components/Screen'
import { Stage } from '../components/Stage'

/** The same vault on a Mac, a PC and the phone. */
export const Scene2Everywhere: React.FC = () => (
  <Stage gap={70}>
    <div style={{ display: 'flex', flexDirection: 'column', gap: 32 }}>
      <Screen name="mac-entropy" device="window" width={768} />
      <Screen name="windows-plex" device="window" width={768} delay={50} />
    </div>
    <Screen name="phone-vault" device="phone" width={462} delay={100} />
    <div style={{ width: 440 }}>
      <Caption align="left" size={64}>
        The same notes on your Mac, your PC <Accent>and your phone.</Accent>
      </Caption>
    </div>
  </Stage>
)
