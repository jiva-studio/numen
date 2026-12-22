import '@fontsource-variable/inter'
import type React from 'react'
import { AbsoluteFill, Series } from 'remotion'
import { Backdrop } from './components/Backdrop'
import { Scene1Away } from './scenes/Scene1Away'
import { Scene2Everywhere } from './scenes/Scene2Everywhere'
import { Scene3Ask } from './scenes/Scene3Ask'
import { Scene4Arrives, type ArrivesLayout } from './scenes/Scene4Arrives'
import { Scene5Answers } from './scenes/Scene5Answers'
import { Scene6Encrypted } from './scenes/Scene6Encrypted'
import { Scene7End } from './scenes/Scene7End'
import { FPS, SECONDS } from './theme'

/** A type and not an interface: Remotion takes the props of a composition as a record. */
export type NumenProPromoProps = { readonly layout: ArrivesLayout }

export const NumenProPromo: React.FC<NumenProPromoProps> = ({ layout }) => (
  <AbsoluteFill>
    <Backdrop />
    <Series>
      <Series.Sequence durationInFrames={SECONDS.away * FPS}>
        <Scene1Away />
      </Series.Sequence>
      <Series.Sequence durationInFrames={SECONDS.everywhere * FPS}>
        <Scene2Everywhere />
      </Series.Sequence>
      <Series.Sequence durationInFrames={SECONDS.ask * FPS}>
        <Scene3Ask />
      </Series.Sequence>
      <Series.Sequence durationInFrames={SECONDS.arrives * FPS}>
        <Scene4Arrives layout={layout} />
      </Series.Sequence>
      <Series.Sequence durationInFrames={SECONDS.answers * FPS}>
        <Scene5Answers />
      </Series.Sequence>
      <Series.Sequence durationInFrames={SECONDS.encrypted * FPS}>
        <Scene6Encrypted />
      </Series.Sequence>
      <Series.Sequence durationInFrames={SECONDS.end * FPS}>
        <Scene7End />
      </Series.Sequence>
    </Series>
  </AbsoluteFill>
)
