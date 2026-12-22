import type React from 'react'
import {
  AbsoluteFill,
  Img,
  interpolate,
  spring,
  staticFile,
  useCurrentFrame,
  useVideoConfig,
} from 'remotion'
import { ChapterPill } from '../components/ChapterPill'
import { COLORS, FONTS } from '../theme'

/** The frame each phone screen appears at. */
const PHONE_SCREENS = [
  { name: 'agent-phone', from: 0 },
  { name: 'agent-phone-starting', from: 445 },
  { name: 'agent-phone-speaking', from: 495 },
  { name: 'agent-phone-send', from: 540 },
  { name: 'agent-phone-answered', from: 585 },
]
const ANSWER_FROM = 215
const PHONE_FROM = 360

const PHONE_WIDTH = 380
const FADE = 10

/** The agent asked on the computer, then told what to do on the phone. */
export const Scene5Agent: React.FC = () => {
  const frame = useCurrentFrame()
  const { fps } = useVideoConfig()

  const intro = spring({ frame: frame - 6, fps, config: { damping: 18, stiffness: 110 } })
  const aside = spring({ frame: frame - PHONE_FROM, fps, config: { damping: 18, stiffness: 82 } })
  const phoneIn = spring({ frame: frame - PHONE_FROM - 12, fps, config: { damping: 17, stiffness: 95 } })
  const exitOpacity = interpolate(frame, [728, 750], [1, 0], {
    extrapolateLeft: 'clamp',
    extrapolateRight: 'clamp',
  })
  const getOpacity = (from: number) =>
    interpolate(frame, [from, from + FADE], [0, 1], {
      extrapolateLeft: 'clamp',
      extrapolateRight: 'clamp',
    })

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
            border: `1.5px solid ${COLORS.paperBorder}`,
            boxShadow: '0 32px 72px rgba(34, 30, 27, 0.16), 0 6px 18px rgba(34, 30, 27, 0.08)',
            opacity: intro,
            transform: `translate(${aside * -220}px, ${(1 - intro) * 30}px)`,
          }}
        >
          <Img src={staticFile('screens/agent-asked-mac-light.webp')} style={{ width: '100%', display: 'block' }} />
          <Img
            src={staticFile('screens/agent-answered-mac-light.webp')}
            style={{ position: 'absolute', inset: 0, width: '100%', opacity: getOpacity(ANSWER_FROM) }}
          />
        </div>

        <div
          style={{
            position: 'absolute',
            width: PHONE_WIDTH,
            boxSizing: 'border-box',
            padding: 12,
            borderRadius: 50,
            backgroundColor: COLORS.darkSquircle,
            boxShadow: '0 36px 80px rgba(25, 23, 21, 0.28), 0 8px 20px rgba(25, 23, 21, 0.14)',
            opacity: phoneIn,
            transform: `translate(${590 + (1 - phoneIn) * 90}px, ${(1 - phoneIn) * 50}px)`,
          }}
        >
          <div style={{ position: 'relative', borderRadius: 38, overflow: 'hidden', aspectRatio: '390 / 844' }}>
            {PHONE_SCREENS.map(({ name, from }) => (
              <Img
                key={name}
                src={staticFile(`screens/${name}-light.webp`)}
                style={{ position: 'absolute', inset: 0, width: '100%', opacity: from === 0 ? 1 : getOpacity(from) }}
              />
            ))}
          </div>
        </div>
      </div>
    </AbsoluteFill>
  )
}
