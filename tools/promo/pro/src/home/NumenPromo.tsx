import type React from 'react'
import { AbsoluteFill, Audio, Series, interpolate, staticFile, useCurrentFrame } from 'remotion'
import { Backdrop } from '../components/Backdrop'
import { HOOK_FRAMES, HookScene } from './HookScene'
import { Narration, type Line } from './Narration'
import { PanelScene, type SceneSpec, type WindowSpec } from './PanelScene'
import { AGENT_MAP, BOOKS, LECTURES, MAP, NOTES, THEMES } from './scenes'
import { Title } from './Title'
import { WindowScene } from './WindowScene'

interface Part {
  readonly name: string
  readonly frames: number
  readonly picture: React.ReactNode
  readonly lines: readonly Line[]
}

const getPanelPart = (spec: SceneSpec, lines: readonly Line[]): Part => ({
  name: spec.video,
  frames: spec.frames,
  picture: <PanelScene spec={spec} />,
  lines,
})

const getWindowPart = (spec: WindowSpec, lines: readonly Line[]): Part => ({
  name: spec.video,
  frames: spec.frames,
  picture: <WindowScene spec={spec} />,
  lines,
})

const Outro: React.FC = () => (
  <Title frame={useCurrentFrame() - 8} line="Turn information into knowledge." address="numen.md" />
)

const PARTS: readonly Part[] = [
  {
    name: 'hook',
    frames: HOOK_FRAMES,
    picture: <HookScene />,
    lines: [
      { at: 20, from: 0, to: 5.8 },
      { at: 366, from: 6.7, to: 9.2 },
    ],
  },
  getPanelPart(NOTES, [{ at: 30, from: 9.75, to: 13.2 }]),
  getPanelPart(MAP, [{ at: 30, from: 13.5, to: 18.35 }]),
  getPanelPart(LECTURES, [{ at: 30, from: 18.75, to: 22.6 }]),
  getWindowPart(BOOKS, [
    { at: 44, from: 22.92, to: 24.6 },
    { at: 148, from: 24.65, to: 28.1 },
  ]),
  getPanelPart(AGENT_MAP, [
    { at: 44, from: 28.45, to: 30.36 },
    { at: 172, from: 30.37, to: 32.7 },
  ]),
  getWindowPart(THEMES, [{ at: 26, from: 33.08, to: 38.7 }]),
  { name: 'outro', frames: 330, picture: <Outro />, lines: [{ at: 20, from: 39.08, to: 42.24 }] },
]

export const PROMO_FRAMES = PARTS.reduce((sum, { frames }) => sum + frames, 0)

/** The video of the home page. */
export const NumenPromo: React.FC = () => {
  const frame = useCurrentFrame()
  const music = interpolate(frame, [0, 48, PROMO_FRAMES - 150, PROMO_FRAMES], [0, 0.16, 0.16, 0], {
    extrapolateLeft: 'clamp',
    extrapolateRight: 'clamp',
  })
  return (
    <AbsoluteFill>
      <Backdrop />
      <Series>
        {PARTS.map(({ name, frames, picture, lines }) => (
          <Series.Sequence key={name} durationInFrames={frames}>
            {picture}
            <Narration lines={lines} />
          </Series.Sequence>
        ))}
      </Series>
      <Audio src={staticFile('audio/bgm-source.mp3')} volume={music} />
    </AbsoluteFill>
  )
}
