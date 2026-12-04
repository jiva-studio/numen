import type React from 'react'
import { Composition } from 'remotion'
import { NumenSyncPromo } from './NumenSyncPromo'
import { FPS, HEIGHT, TIMING, WIDTH } from './theme'

export const RemotionRoot: React.FC = () => {
  return (
    <Composition
      id="NumenSyncPromo"
      component={NumenSyncPromo}
      durationInFrames={TIMING.totalFrames}
      fps={FPS}
      width={WIDTH}
      height={HEIGHT}
      defaultProps={{
        hasVoiceover: true,
        hasMusic: true,
      }}
    />
  )
}
