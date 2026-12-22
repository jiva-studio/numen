import type React from 'react'
import { Composition, Still } from 'remotion'
import { HomeCover } from './home/HomeCover'
import { NumenPromo, PROMO_FRAMES } from './home/NumenPromo'
import { NumenProPromo } from './NumenProPromo'
import { Cover } from './scenes/Cover'
import { FPS, HEIGHT, TIMING, WIDTH } from './theme'

export const RemotionRoot: React.FC = () => {
  return (
    <>
      <Composition
        id="NumenProPromo"
        component={NumenProPromo}
        durationInFrames={TIMING.totalFrames}
        fps={FPS}
        width={WIDTH}
        height={HEIGHT}
        defaultProps={{
          hasVoiceover: true,
          hasMusic: true,
        }}
      />
      <Composition
        id="NumenPromo"
        component={NumenPromo}
        durationInFrames={PROMO_FRAMES}
        fps={FPS}
        width={WIDTH}
        height={HEIGHT}
      />
      <Still id="Cover" component={Cover} width={WIDTH} height={HEIGHT} />
      <Still id="HomeCover" component={HomeCover} width={WIDTH} height={HEIGHT} />
    </>
  )
}
