import type React from 'react'
import {
  AbsoluteFill,
  interpolate,
  interpolateColors,
  spring,
  useCurrentFrame,
  useVideoConfig,
} from 'remotion'
import { Lock, ShieldCheck } from 'lucide-react'
import { ChapterPill } from '../components/ChapterPill'
import { MiniPhone, MiniWindow } from '../components/MiniDevices'
import { COLORS, FONTS } from '../theme'

const WINDOW_WIDTH = 720
const WINDOW_X = -550
const PHONE_WIDTH = 310
const PHONE_X = 755

const CARD_WIDTH = 560
/** Where the note rides between the devices, from the middle of the picture. */
const RIDE = [130, 280] as const
/** The size of the note while it lies on a screen. */
const ON_SCREEN = 0.5

const LEAVES_AT = 34
const SEALS_AT = 104
const ARRIVES_AT = 372
const OPENS_AT = 418
const SHOWN_AT = 478

const WORD_STEP = 2
const WORD_LENGTH = 12

const CLAMP = { extrapolateLeft: 'clamp', extrapolateRight: 'clamp' } as const

const TITLE = 'Entropy as missing information'
const TEXT =
  'The average number of yes-or-no questions a message leaves open. A fair coin leaves one; a coin that always lands heads leaves none.'

/** A note leaves the computer, rides with every word covered, and opens again on the phone. */
export const Scene3Private: React.FC = () => {
  const frame = useCurrentFrame()
  const { fps } = useVideoConfig()

  const intro = spring({ frame: frame - 8, fps, config: { damping: 18, stiffness: 110 } })
  const leave = spring({ frame: frame - LEAVES_AT, fps, config: { damping: 22, stiffness: 70 } })
  const arrive = spring({ frame: frame - ARRIVES_AT, fps, config: { damping: 22, stiffness: 70 } })
  const shown = interpolate(frame, [SHOWN_AT, SHOWN_AT + 20], [0, 1], CLAMP)
  const headlineIn = spring({ frame: frame - 185, fps, config: { damping: 18, stiffness: 110 } })
  const exitOpacity = interpolate(frame, [605, 630], [1, 0], CLAMP)

  const riding = interpolate(frame, [LEAVES_AT, ARRIVES_AT + 40], [...RIDE], CLAMP)
  const cardX = WINDOW_X * (1 - leave) + riding * (leave - arrive) + PHONE_X * arrive
  const cardScale = ON_SCREEN + (1 - ON_SCREEN) * (leave - arrive)
  const cardOpacity = interpolate(leave, [0, 0.3], [0, 1], CLAMP) * (1 - shown)

  return (
    <AbsoluteFill style={{ opacity: exitOpacity, fontFamily: FONTS.sans }}>
      <div
        style={{
          position: 'absolute',
          top: 52,
          left: 0,
          right: 0,
          display: 'flex',
          justifyContent: 'center',
          opacity: intro,
          transform: `translateY(${(1 - intro) * 16}px)`,
        }}
      >
        <ChapterPill label="02 · End-to-End Encrypted" />
      </div>

      <div
        style={{
          position: 'absolute',
          top: 150,
          left: 0,
          right: 0,
          height: 640,
          display: 'flex',
          alignItems: 'center',
          justifyContent: 'center',
        }}
      >
        <Endpoint x={WINDOW_X} intro={intro}>
          <MiniWindow width={WINDOW_WIDTH} screen="screens/sync-mac-light.webp" />
        </Endpoint>
        <Endpoint x={PHONE_X} intro={intro}>
          <MiniPhone
            width={PHONE_WIDTH}
            before="screens/agent/phone.webp"
            after="screens/sync-note-phone-light.webp"
            arrived={shown}
          />
        </Endpoint>
        <div
          style={{
            position: 'absolute',
            transform: `translateX(${cardX}px) scale(${cardScale})`,
            opacity: cardOpacity,
          }}
        >
          <Note frame={frame} />
        </div>
      </div>

      <div
        style={{
          position: 'absolute',
          bottom: 122,
          left: 0,
          right: 0,
          textAlign: 'center',
          padding: '0 180px',
          opacity: headlineIn,
          transform: `translateY(${(1 - headlineIn) * 24}px)`,
        }}
      >
        <h2
          style={{
            fontSize: 60,
            fontWeight: 700,
            letterSpacing: '-0.03em',
            color: COLORS.ink,
            margin: 0,
            lineHeight: 1.16,
          }}
        >
          Not even we can read{' '}
          <span style={{ color: COLORS.terracotta }}>a single word.</span>
        </h2>
        <div
          style={{
            marginTop: 18,
            display: 'inline-flex',
            alignItems: 'center',
            gap: 10,
            fontSize: 22,
            fontWeight: 500,
            color: COLORS.inkSoft,
          }}
        >
          <ShieldCheck size={22} color={COLORS.syncedGreen} />
          <span>Encrypted before it ever leaves your device.</span>
        </div>
      </div>
    </AbsoluteFill>
  )
}

const Endpoint: React.FC<{
  readonly x: number
  readonly intro: number
  readonly children: React.ReactNode
}> = ({ x, intro, children }) => (
  <div
    style={{
      position: 'absolute',
      transform: `translate(${x}px, ${(1 - intro) * 24}px)`,
      opacity: intro,
    }}
  >
    {children}
  </div>
)

const Note: React.FC<{ readonly frame: number }> = ({ frame }) => {
  const title = TITLE.split(' ')
  const text = TEXT.split(' ')
  const sealed =
    interpolate(frame, [SEALS_AT, SEALS_AT + 50], [0, 1], CLAMP) -
    interpolate(frame, [OPENS_AT, OPENS_AT + 40], [0, 1], CLAMP)

  return (
    <div
      style={{
        position: 'relative',
        width: CARD_WIDTH,
        boxSizing: 'border-box',
        padding: '28px 30px 30px',
        borderRadius: 26,
        backgroundColor: COLORS.paperElevated,
        border: `2px solid ${interpolateColors(sealed, [0, 1], [COLORS.paperBorder, COLORS.terracotta])}`,
        boxShadow: '0 36px 80px rgba(34, 30, 27, 0.20), 0 8px 20px rgba(34, 30, 27, 0.08)',
      }}
    >
      <div
        style={{
          fontSize: 34,
          lineHeight: 1.25,
          fontWeight: 700,
          letterSpacing: '-0.02em',
          color: COLORS.ink,
          marginBottom: 14,
        }}
      >
        {title.map((word, index) => (
          <Word key={index} word={word} index={index} frame={frame} />
        ))}
      </div>
      <div style={{ fontSize: 25, lineHeight: 1.55, color: COLORS.inkSoft }}>
        {text.map((word, index) => (
          <Word key={index} word={word} index={title.length + index} frame={frame} />
        ))}
      </div>
      <div
        style={{
          position: 'absolute',
          top: -26,
          right: 28,
          width: 52,
          height: 52,
          borderRadius: 99,
          backgroundColor: COLORS.terracotta,
          boxShadow: '0 10px 24px rgba(168, 84, 36, 0.35)',
          display: 'flex',
          alignItems: 'center',
          justifyContent: 'center',
          transform: `scale(${sealed})`,
        }}
      >
        <Lock size={25} color={COLORS.paperElevated} strokeWidth={2.4} />
      </div>
    </div>
  )
}

/** A word that a bar covers from the left, and later uncovers the same way. */
const Word: React.FC<{
  readonly word: string
  readonly index: number
  readonly frame: number
}> = ({ word, index, frame }) => {
  const getPart = (from: number) => {
    const start = from + index * WORD_STEP
    return interpolate(frame, [start, start + WORD_LENGTH], [0, 100], CLAMP)
  }
  const covered = getPart(SEALS_AT)
  const opened = getPart(OPENS_AT)
  return (
    <>
      <span style={{ position: 'relative', display: 'inline-block' }}>
        <span style={{ clipPath: `inset(0 ${opened > 0 ? 100 - opened : 0}% 0 ${opened > 0 ? 0 : covered}%)` }}>
          {word}
        </span>
        <span
          style={{
            position: 'absolute',
            inset: '16% -1px',
            borderRadius: 6,
            backgroundColor: COLORS.ink,
            clipPath: `inset(0 ${100 - covered}% 0 ${opened}%)`,
          }}
        />
      </span>{' '}
    </>
  )
}
