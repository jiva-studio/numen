import '@fontsource-variable/nunito-sans'
import type React from 'react'
import {
  AbsoluteFill,
  OffthreadVideo,
  Sequence,
  interpolate,
  spring,
  staticFile,
  useCurrentFrame,
} from 'remotion'
import { Backdrop } from '../components/Backdrop'
import { Title } from '../home/Title'
import { COLORS, FPS } from '../theme'
import { TourSounds } from './TourSounds'
import { CROSSING, END, getMark, getMarkAfter } from './tour'

/** The shape of a phone of today, 412 by 892. */
const SCREEN = { width: 453, height: 981 } as const
const BEZEL = 13
const PHONE_LEFT = 1236
const CAPTION_LEFT = 205

interface Caption {
  readonly from: number
  readonly lines: readonly string[]
  /** The word in terracotta. */
  readonly stress: string
}

/** What happens on the phone, in the words of the store screenshots. */
const CAPTIONS: readonly Caption[] = [
  { from: 0, lines: ['See how your', 'ideas connect'], stress: 'connect' },
  { from: getMark('listen').at - 0.15, lines: ['Say what', 'you need'], stress: 'Say' },
  { from: getMark('sent').at, lines: ['Numen writes', 'the note'], stress: 'writes' },
  { from: getMark('sent').at + 2.5, lines: ['And links it', 'to the others'], stress: 'links' },
  {
    from: getMarkAfter('tap', getMark('sent').at).at + 0.35,
    lines: ['Read it,', 'follow a link'],
    stress: 'link',
  },
  { from: getMark('listen', 1).at - 0.15, lines: ['Ask it', 'for more'], stress: 'more' },
  { from: getMark('sent', 1).at, lines: ['It adds to', 'your note'], stress: 'adds' },
]

const FIELD = 'radial-gradient(ellipse 75% 95% at 50% 45%, #D3DDCF, #B6C4B3)'

/** The pages of notes stay faint, so that the eye goes to the phone and the words. */
const PAGES_SHOWN = 0.6
const CAPTION_LIGHT =
  'radial-gradient(ellipse 36% 34% at 31% 50%, rgba(207, 218, 203, 0.92) 40%, rgba(207, 218, 203, 0) 100%)'

const clamp = { extrapolateLeft: 'clamp', extrapolateRight: 'clamp' } as const

const CaptionLine: React.FC<{ line: string; stress: string }> = ({ line, stress }) => {
  const start = line.indexOf(stress)
  if (start === -1) return <div>{line}</div>
  return (
    <div>
      {line.slice(0, start)}
      <span style={{ color: COLORS.terracotta }}>{stress}</span>
      {line.slice(start + stress.length)}
    </div>
  )
}

const CaptionText: React.FC<{ caption: Caption; until: number }> = ({ caption, until }) => {
  const frame = useCurrentFrame()
  const enter =
    caption.from === 0
      ? 1
      : spring({ frame: frame - (caption.from + 0.12) * FPS, fps: FPS, config: { damping: 20 } })
  const leave = interpolate(frame, [(until - 0.12) * FPS, (until + 0.12) * FPS], [1, 0], clamp)
  return (
    <div
      style={{
        position: 'absolute',
        left: CAPTION_LEFT,
        top: 0,
        bottom: 0,
        display: 'flex',
        flexDirection: 'column',
        justifyContent: 'center',
        fontFamily: '"Nunito Sans Variable", sans-serif',
        fontSize: 142,
        fontWeight: 800,
        lineHeight: 1.06,
        letterSpacing: '-0.035em',
        color: COLORS.ink,
        whiteSpace: 'nowrap',
        opacity: Math.min(enter, leave),
        transform: `translateY(${(1 - enter) * 34}px)`,
      }}
    >
      {caption.lines.map((line) => (
        <CaptionLine key={line} line={line} stress={caption.stress} />
      ))}
    </div>
  )
}

const Phone: React.FC = () => (
  <div
    style={{
      position: 'absolute',
      left: PHONE_LEFT,
      top: (1080 - SCREEN.height) / 2 - BEZEL,
      padding: BEZEL,
      borderRadius: 69,
      background: COLORS.darkSquircle,
      boxShadow: '0 44px 88px -12px rgba(38, 30, 22, 0.5), 0 12px 30px rgba(38, 30, 22, 0.3)',
    }}
  >
    <div style={{ ...SCREEN, borderRadius: 56, overflow: 'hidden' }}>
      <OffthreadVideo
        src={staticFile('phone/screen-wide.mp4')}
        style={{ width: '100%', height: '100%', objectFit: 'cover' }}
        muted
      />
    </div>
    <div
      style={{
        position: 'absolute',
        top: BEZEL + 16,
        left: '50%',
        width: 15,
        height: 15,
        marginLeft: -7.5,
        borderRadius: '50%',
        background: COLORS.darkSquircle,
      }}
    />
  </div>
)

const Outro: React.FC = () => {
  const frame = useCurrentFrame()
  return (
    <AbsoluteFill style={{ opacity: interpolate(frame, [0, CROSSING * FPS], [0, 1], clamp) }}>
      <Title frame={frame - 8} line="Turn information into knowledge." address="numen.md" />
    </AbsoluteFill>
  )
}

/** The tour of the phone for Google Play: the whole phone, and beside it what happens on it. */
export const PhoneTourWide: React.FC = () => {
  const frame = useCurrentFrame()
  const shown = interpolate(frame, [(END - 0.05) * FPS, (END + 0.3) * FPS], [1, 0], clamp)
  return (
    <AbsoluteFill style={{ background: FIELD }}>
      <AbsoluteFill style={{ opacity: PAGES_SHOWN, filter: 'blur(3px)', transform: 'scale(1.02)' }}>
        <Backdrop />
      </AbsoluteFill>
      <AbsoluteFill style={{ opacity: shown, background: CAPTION_LIGHT }} />
      <AbsoluteFill style={{ opacity: shown }}>
        {CAPTIONS.map((caption, index) => (
          <CaptionText
            key={caption.from}
            caption={caption}
            until={CAPTIONS[index + 1]?.from ?? END + 1}
          />
        ))}
        <Phone />
      </AbsoluteFill>
      <Sequence from={Math.round((END + 0.1) * FPS)}>
        <Outro />
      </Sequence>
      <TourSounds />
    </AbsoluteFill>
  )
}
