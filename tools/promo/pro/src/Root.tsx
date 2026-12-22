import type React from 'react'
import { Composition } from 'remotion'
import { NumenProPromo, type NumenProPromoProps } from './NumenProPromo'
import { FPS, HEIGHT, SECONDS, WIDTH } from './theme'

const DEFAULTS: NumenProPromoProps = { layout: 'equal' }

export const RemotionRoot: React.FC = () => (
  <Composition
    id="NumenProPromo"
    component={NumenProPromo}
    durationInFrames={Object.values(SECONDS).reduce((sum, seconds) => sum + seconds, 0) * FPS}
    fps={FPS}
    width={WIDTH}
    height={HEIGHT}
    defaultProps={DEFAULTS}
  />
)
