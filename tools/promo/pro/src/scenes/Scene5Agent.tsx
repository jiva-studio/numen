import type React from 'react'
import {
  AbsoluteFill,
  Easing,
  Img,
  interpolate,
  spring,
  staticFile,
  useCurrentFrame,
  useVideoConfig,
} from 'remotion'
import shots from '../agentShots.json'
import { ChapterPill } from '../components/ChapterPill'
import { Touch } from '../components/Touch'
import { COLORS, FONTS } from '../theme'

/** The size of each screen in the pixels of the app. */
const WINDOW = { width: 1180, height: 740 }
const PHONE = { width: 390, height: 844 }

const TYPING_FROM = 34
const TYPING_STEP = 3.4
const ASKED_AT = 172
const ANSWER_FROM = 214
const ANSWER_STEP = 4.6

const PHONE_FROM = 372
const HOLD_FROM = 444
const SPEECH_FROM = 462
const SPEECH_STEP = 13
const RELEASED_AT = 588
const SENT_AT = 608
const ANSWERED_AT = 626

const PHONE_WIDTH = 380
const BEZEL = 12

const CLAMP = { extrapolateLeft: 'clamp', extrapolateRight: 'clamp' } as const

interface Part {
  readonly x: number
  readonly y: number
  readonly width: number
  readonly height: number
}

const getPicture = (name: string) => staticFile(`screens/agent/${name}.webp`)
const getNumbered = (name: string, index: number) => `${name}-${String(index).padStart(2, '0')}`

/** Where a part of a screen lies in it, in percent, so that it holds at any size of the screen. */
const placePart = (part: Part, screen: { width: number; height: number }) =>
  ({
    position: 'absolute',
    left: `${(part.x / screen.width) * 100}%`,
    top: `${(part.y / screen.height) * 100}%`,
    width: `${(part.width / screen.width) * 100}%`,
    height: `${(part.height / screen.height) * 100}%`,
  }) as const

/** The picture of the agent pane at the frame, null while the pane is empty. */
const getPanePicture = (frame: number): string | null => {
  if (frame >= ANSWER_FROM) {
    const word = Math.floor((frame - ANSWER_FROM) / ANSWER_STEP)
    return getNumbered('answer', Math.min(word, shots.window.answer - 1))
  }
  if (frame >= ASKED_AT) return 'asked'
  const letter = Math.floor((frame - TYPING_FROM) / TYPING_STEP)
  return letter < 0 ? null : getNumbered('typed', Math.min(letter, shots.window.typed - 1))
}

/** The picture of the message on the phone at the frame, null before the first word. */
const getMessagePicture = (frame: number): string | null => {
  if (frame >= RELEASED_AT) return 'ready'
  const word = Math.floor((frame - SPEECH_FROM) / SPEECH_STEP)
  return word < 0 ? null : getNumbered('spoken', Math.min(word, shots.phone.spoken - 1))
}

/** The agent asked on the computer, then told what to do on the phone. */
export const Scene5Agent: React.FC = () => {
  const frame = useCurrentFrame()
  const { fps } = useVideoConfig()

  const intro = spring({ frame: frame - 6, fps, config: { damping: 18, stiffness: 110 } })
  const aside = spring({ frame: frame - PHONE_FROM, fps, config: { damping: 22, stiffness: 82 } })
  const phoneIn = spring({
    frame: frame - PHONE_FROM - 10,
    fps,
    config: { damping: 20, stiffness: 95 },
  })
  const exitOpacity = interpolate(frame, [728, 750], [1, 0], CLAMP)
  const panePicture = getPanePicture(frame)

  return (
    <AbsoluteFill style={{ opacity: exitOpacity, fontFamily: FONTS.sans }}>
      <div
        style={{
          position: 'absolute',
          top: 52,
          left: 0,
          right: 0,
          display: 'flex',
          flexDirection: 'column',
          alignItems: 'center',
          gap: 14,
          opacity: intro,
          transform: `translateY(${(1 - intro) * 16}px)`,
        }}
      >
        <ChapterPill label="04 · Your Agent" />
        <div style={{ fontSize: 42, fontWeight: 700, letterSpacing: '-0.03em', color: COLORS.ink }}>
          Just ask your agent.
        </div>
      </div>

      <div
        style={{
          position: 'absolute',
          inset: 0,
          display: 'flex',
          alignItems: 'center',
          justifyContent: 'center',
          paddingTop: 140,
        }}
      >
        <div
          style={{
            position: 'absolute',
            width: interpolate(aside, [0, 1], [1240, 1140]),
            borderRadius: 18,
            overflow: 'hidden',
            boxShadow: `0 0 0 1.5px ${COLORS.paperBorder}, 0 32px 72px rgba(34, 30, 27, 0.16), 0 6px 18px rgba(34, 30, 27, 0.08)`,
            opacity: intro,
            transform: `translate(${aside * -220}px, ${(1 - intro) * 30}px)`,
          }}
        >
          <Img src={getPicture('window')} style={{ width: '100%', display: 'block' }} />
          {panePicture !== null && (
            <Img src={getPicture(panePicture)} style={placePart(shots.window.part, WINDOW)} />
          )}
        </div>

        <div
          style={{
            position: 'absolute',
            width: PHONE_WIDTH,
            boxSizing: 'border-box',
            padding: BEZEL,
            borderRadius: 50,
            backgroundColor: COLORS.darkSquircle,
            boxShadow: '0 36px 80px rgba(25, 23, 21, 0.28), 0 8px 20px rgba(25, 23, 21, 0.14)',
            opacity: phoneIn,
            transform: `translate(${590 + (1 - phoneIn) * 90}px, ${(1 - phoneIn) * 50}px)`,
          }}
        >
          <PhoneScreen frame={frame} />
        </div>
      </div>
    </AbsoluteFill>
  )
}

const PhoneScreen: React.FC<{ readonly frame: number }> = ({ frame }) => {
  const { fps } = useVideoConfig()
  const { part, card } = shots.phone
  const message = getMessagePicture(frame)
  const messageIn = interpolate(frame, [SPEECH_FROM, SPEECH_FROM + 8], [0, 1], CLAMP)
  const messageOut = interpolate(frame, [ANSWERED_AT, ANSWERED_AT + 10], [1, 0], CLAMP)
  const cardIn = spring({ frame: frame - ANSWERED_AT - 6, fps, config: { damping: 20, stiffness: 120 } })
  const cardStart = `${((card.y - part.y) / part.height) * 100}%`
  const cardEnd = `${((part.y + part.height - card.y - card.height) / part.height) * 100}%`

  return (
    <div
      style={{
        position: 'relative',
        borderRadius: 38,
        overflow: 'hidden',
        aspectRatio: `${PHONE.width} / ${PHONE.height}`,
      }}
    >
      <Img src={getPicture('phone')} style={{ width: '100%', display: 'block' }} />
      {message !== null && (
        <Img
          src={getPicture(message)}
          style={{ ...placePart(part, PHONE), opacity: messageIn * messageOut }}
        />
      )}
      <Img
        src={getPicture('answered')}
        style={{
          ...placePart(part, PHONE),
          clipPath: `inset(${cardStart} 3% ${cardEnd} 3% round 18px)`,
          opacity: interpolate(cardIn, [0, 0.6], [0, 1], CLAMP),
          transform: `translateY(${(1 - Easing.out(Easing.quad)(Math.min(cardIn, 1))) * 60}px)`,
        }}
      />
      <Touch x="87.5%" y="94.3%" from={HOLD_FROM} to={RELEASED_AT} frame={frame} />
      <Touch x="87.5%" y="94.3%" from={SENT_AT} to={SENT_AT + 10} frame={frame} />
    </div>
  )
}
