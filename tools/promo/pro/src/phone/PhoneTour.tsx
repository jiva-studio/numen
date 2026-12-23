import type React from 'react'
import {
  AbsoluteFill,
  OffthreadVideo,
  Sequence,
  interpolate,
  staticFile,
  useCurrentFrame,
} from 'remotion'
import { Title } from '../home/Title'
import { FPS } from '../theme'
import { TourSounds } from './TourSounds'
import { CROSSING, END } from './tour'

export const PHONE_WIDTH = 1080
export const PHONE_HEIGHT = 1920

const PAPER = '#FAF4E8'

const clamp = { extrapolateLeft: 'clamp', extrapolateRight: 'clamp' } as const

const Outro: React.FC = () => {
  const frame = useCurrentFrame()
  return (
    <AbsoluteFill
      style={{
        background: PAPER,
        opacity: interpolate(frame, [0, CROSSING * FPS], [0, 1], clamp),
      }}
    >
      <Title frame={frame - 8} line="Turn information into knowledge." address="numen.md" />
    </AbsoluteFill>
  )
}

/** The tour of the phone, upright. */
export const PhoneTour: React.FC = () => (
  <AbsoluteFill style={{ background: PAPER }}>
    <OffthreadVideo
      src={staticFile('phone/screen.mp4')}
      style={{ width: PHONE_WIDTH, height: PHONE_HEIGHT, objectFit: 'cover' }}
      muted
    />
    <Sequence from={Math.round((END - 0.05) * FPS)}>
      <Outro />
    </Sequence>
    <TourSounds />
  </AbsoluteFill>
)
