import type React from 'react'
import { Composition, Still } from 'remotion'
import { HomeCover } from './home/HomeCover'
import { NumenPromo, PROMO_FRAMES } from './home/NumenPromo'
import { NumenProPromo } from './NumenProPromo'
import { PHONE_HEIGHT, PHONE_WIDTH, PhoneTour } from './phone/PhoneTour'
import { PhoneTourWide } from './phone/PhoneTourWide'
import { TOUR_FRAMES } from './phone/tour'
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
      <Composition
        id="PhoneTour"
        component={PhoneTour}
        durationInFrames={TOUR_FRAMES}
        fps={FPS}
        width={PHONE_WIDTH}
        height={PHONE_HEIGHT}
      />
      <Composition
        id="PhoneTourWide"
        component={PhoneTourWide}
        durationInFrames={TOUR_FRAMES}
        fps={FPS}
        width={WIDTH}
        height={HEIGHT}
      />
      <Still id="Cover" component={Cover} width={WIDTH} height={HEIGHT} />
      <Still id="HomeCover" component={HomeCover} width={WIDTH} height={HEIGHT} />
      <Still
        id="PlexCover"
        component={HomeCover}
        width={WIDTH}
        height={HEIGHT}
        defaultProps={{ windowImage: 'home/plex-window.webp', plan: 'Plex' }}
      />
    </>
  )
}
