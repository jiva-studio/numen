import type React from 'react'
import { AbsoluteFill, Audio, Sequence, interpolate, staticFile, useCurrentFrame } from 'remotion'
import { Backdrop } from './components/Backdrop'
import { Scene1Hook } from './scenes/Scene1Hook'
import { Scene2EveryDevice } from './scenes/Scene2EveryDevice'
import { Scene3Private } from './scenes/Scene3Private'
import { Scene4ZeroData } from './scenes/Scene4ZeroData'
import { Scene5Agent } from './scenes/Scene5Agent'
import { Scene6Outro } from './scenes/Scene6Outro'
import { TIMING } from './theme'

export interface NumenProPromoProps {
  hasVoiceover?: boolean
  hasMusic?: boolean
}

export const NumenProPromo: React.FC<NumenProPromoProps> = ({
  hasVoiceover = false,
  hasMusic = true,
}) => {
  const frame = useCurrentFrame()

  // Smooth BGM fade in/out (gentle -12dB bed under Halit voiceover)
  const bgmVolume = interpolate(
    frame,
    [0, 48, TIMING.totalFrames - 150, TIMING.totalFrames],
    [0, 0.16, 0.16, 0],
    { extrapolateLeft: 'clamp', extrapolateRight: 'clamp' },
  )

  return (
    <AbsoluteFill>
      <Backdrop />

      <Sequence from={TIMING.s1Start} durationInFrames={TIMING.s1Dur}>
        <Scene1Hook />
      </Sequence>

      <Sequence from={TIMING.s2Start} durationInFrames={TIMING.s2Dur}>
        <Scene2EveryDevice />
      </Sequence>

      <Sequence from={TIMING.s3Start} durationInFrames={TIMING.s3Dur}>
        <Scene3Private />
      </Sequence>

      <Sequence from={TIMING.s4Start} durationInFrames={TIMING.s4Dur}>
        <Scene4ZeroData />
      </Sequence>

      <Sequence from={TIMING.s5Start} durationInFrames={TIMING.s5Dur}>
        <Scene5Agent />
      </Sequence>

      <Sequence from={TIMING.s6Start} durationInFrames={TIMING.s6Dur}>
        <Scene6Outro />
      </Sequence>

      {hasMusic && <Audio src={staticFile('audio/bgm-source.mp3')} volume={bgmVolume} />}
      {hasVoiceover && <Audio src={staticFile('audio/voiceover.mp3')} volume={1} />}
    </AbsoluteFill>
  )
}
