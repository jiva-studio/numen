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
import { COLORS, FONTS } from '../theme'
import { ChapterPill } from '../components/ChapterPill'
import { MiniLaptop, MiniPhone } from '../components/MiniDevices'

const LAPTOP_WIDTH = 470
const PHONE_WIDTH = 240
const CARD_WIDTH = 570
/** The inner edges of the devices, from the middle of the picture. */
const LAPTOP_EDGE = -420
const PHONE_EDGE = 570
const GAP = 34

const LAPTOP_X = LAPTOP_EDGE - LAPTOP_WIDTH / 2
const PHONE_X = PHONE_EDGE + PHONE_WIDTH / 2
const CARD_START = LAPTOP_EDGE + GAP + CARD_WIDTH / 2
const CARD_END = PHONE_EDGE - GAP - CARD_WIDTH / 2
const CARD_MIDDLE = (CARD_START + CARD_END) / 2

/** A note leaves the laptop, travels sealed, and opens again at the phone. */
export const Scene3Private: React.FC = () => {
  const frame = useCurrentFrame()
  const { fps } = useVideoConfig()

  const intro = spring({ frame: frame - 8, fps, config: { damping: 18, stiffness: 110 } })

  const leave = spring({ frame: frame - 34, fps, config: { damping: 20, stiffness: 80 } })
  const moveToCenter = spring({ frame: frame - 115, fps, config: { damping: 18, stiffness: 70 } })
  const moveToPhone = spring({ frame: frame - 370, fps, config: { damping: 18, stiffness: 70 } })

  // Smooth continuous encryption morph (0 -> 1 over 42 frames) & decryption morph (1 -> 0 over 42 frames)
  const encryptT = interpolate(frame, [130, 178], [0, 1], {
    extrapolateLeft: 'clamp',
    extrapolateRight: 'clamp',
  })
  const decryptT = interpolate(frame, [415, 462], [0, 1], {
    extrapolateLeft: 'clamp',
    extrapolateRight: 'clamp',
  })
  const sealed = Math.max(0, Math.min(1, encryptT - decryptT))

  // Sweeping terracotta shimmer wave during encryption & decryption
  const encryptWaveX = interpolate(frame, [128, 182], [-120, 120], {
    extrapolateLeft: 'clamp',
    extrapolateRight: 'clamp',
  })
  const encryptWaveOpacity = interpolate(frame, [128, 155, 182], [0, 0.85, 0], {
    extrapolateLeft: 'clamp',
    extrapolateRight: 'clamp',
  })

  const lockPop = spring({ frame: frame - 155, fps, config: { damping: 13, stiffness: 150 } })
  const lockRing = interpolate(frame, [160, 240], [0, 1], {
    extrapolateLeft: 'clamp',
    extrapolateRight: 'clamp',
  })
  const headlineIn = spring({ frame: frame - 185, fps, config: { damping: 18, stiffness: 110 } })

  const exitOpacity = interpolate(frame, [605, 630], [1, 0], {
    extrapolateLeft: 'clamp',
    extrapolateRight: 'clamp',
  })

  const cardX = interpolate(
    leave + moveToCenter + moveToPhone,
    [0, 1, 2, 3],
    [LAPTOP_X, CARD_START, CARD_MIDDLE, CARD_END],
  )

  // Smooth color interpolation (never snaps!)
  const cardBg = interpolateColors(sealed, [0, 1], ['#FFFFFF', '#1F1C19'])
  const cardBorder = interpolateColors(sealed, [0, 1], ['#E5DFD3', '#A85424'])
  const noteBlur = interpolate(sealed, [0, 0.6], [0, 10], { extrapolateRight: 'clamp' })

  const path = PHONE_EDGE - LAPTOP_EDGE
  const travelled = interpolate(moveToCenter + moveToPhone, [0, 2], [0.1, 1], {
    extrapolateRight: 'clamp',
  })

  return (
    <AbsoluteFill
      style={{
        opacity: exitOpacity,
        fontFamily: FONTS.sans,
      }}
    >
      {/* Top badge */}
      <div
        style={{
          position: 'absolute',
          top: 72,
          left: 0,
          right: 0,
          display: 'flex',
          flexDirection: 'column',
          alignItems: 'center',
          opacity: intro,
          transform: `translateY(${(1 - intro) * 16}px)`,
        }}
      >
        <ChapterPill label="02 · End-to-End Encrypted" />
      </div>

      {/* Center Stage */}
      <div
        style={{
          position: 'absolute',
          top: 225,
          left: 0,
          right: 0,
          height: 440,
          display: 'flex',
          alignItems: 'center',
          justifyContent: 'center',
        }}
      >
        <svg
          width={1920}
          height={120}
          viewBox="-960 -60 1920 120"
          style={{ position: 'absolute', opacity: intro }}
        >
          <line
            x1={LAPTOP_EDGE}
            x2={PHONE_EDGE}
            stroke={COLORS.paperBorder}
            strokeWidth={3}
            strokeDasharray="8 10"
          />
          <line
            x1={LAPTOP_EDGE}
            x2={LAPTOP_EDGE + path * travelled * leave}
            stroke={COLORS.terracotta}
            strokeWidth={4}
          />
        </svg>

        <Endpoint x={LAPTOP_X} intro={intro} label="Your Mac" arrived={0}>
          <MiniLaptop width={LAPTOP_WIDTH} screen="screens/sync-mac-light.webp" />
        </Endpoint>
        <Endpoint x={PHONE_X} intro={intro} label="Your Phone" arrived={decryptT}>
          <MiniPhone
            width={PHONE_WIDTH}
            before="screens/agent/phone.webp"
            after="screens/sync-note-phone-light.webp"
            arrived={decryptT}
          />
        </Endpoint>

        <div
          style={{
            position: 'relative',
            width: CARD_WIDTH,
            boxSizing: 'border-box',
            padding: '26px 30px',
            borderRadius: 28,
            backgroundColor: cardBg,
            border: `2px solid ${cardBorder}`,
            boxShadow: `0 30px 72px rgba(25, 23, 21, ${interpolate(sealed, [0, 1], [0.11, 0.30])})`,
            transform: `translateX(${cardX}px) scale(${0.5 + leave * 0.5})`,
            opacity: interpolate(leave, [0, 0.35], [0, 1], { extrapolateRight: 'clamp' }),
            overflow: 'hidden',
          }}
        >
          {/* Sweeping terracotta encryption wave */}
          <div
            style={{
              position: 'absolute',
              inset: 0,
              background:
                'linear-gradient(90deg, transparent 0%, rgba(168, 84, 36, 0.36) 50%, transparent 100%)',
              transform: `translateX(${encryptWaveX}%)`,
              opacity: encryptWaveOpacity,
              pointerEvents: 'none',
              zIndex: 5,
            }}
          />

          {/* Readable Note Content (blurs & fades smoothly into locked state) */}
          <div
            style={{
              opacity: 1 - sealed,
              filter: `blur(${noteBlur}px)`,
              transform: `scale(${1 - sealed * 0.04})`,
            }}
          >
            <div
              style={{
                display: 'flex',
                alignItems: 'center',
                justifyContent: 'space-between',
                height: 24,
                marginBottom: 10,
              }}
            >
              <span
                style={{
                  fontSize: 16,
                  fontWeight: 700,
                  letterSpacing: '0.08em',
                  textTransform: 'uppercase',
                  color: COLORS.terracotta,
                }}
              >
                Shannon entropy.md
              </span>
            </div>
            <div
              style={{
                fontSize: 33,
                fontWeight: 700,
                color: COLORS.ink,
                letterSpacing: '-0.02em',
                marginBottom: 10,
              }}
            >
              Entropy as missing information
            </div>
            <div
              style={{
                fontSize: 22,
                lineHeight: 1.45,
                textWrap: 'balance',
                color: COLORS.inkSoft,
                fontStyle: 'italic',
              }}
            >
              &ldquo;A message tells as much as it was unlikely to be sent.&rdquo;
            </div>
          </div>

          {/* Sealed Private Layer (fades & scales in smoothly) */}
          <div
            style={{
              position: 'absolute',
              inset: 0,
              display: 'flex',
              flexDirection: 'column',
              alignItems: 'center',
              justifyContent: 'center',
              gap: 16,
              opacity: sealed,
              transform: `scale(${0.92 + sealed * 0.08})`,
            }}
          >
            <div style={{ position: 'relative', display: 'flex', alignItems: 'center', justifyContent: 'center' }}>
              <div
                style={{
                  position: 'absolute',
                  width: 68,
                  height: 68,
                  borderRadius: 20,
                  border: `2.5px solid ${COLORS.terracotta}`,
                  transform: `scale(${1 + lockRing * 0.95})`,
                  opacity: Math.max(0, 1 - lockRing) * 0.7 * sealed,
                }}
              />
              <div
                style={{
                  width: 68,
                  height: 68,
                  borderRadius: 20,
                  backgroundColor: COLORS.terracotta,
                  display: 'flex',
                  alignItems: 'center',
                  justifyContent: 'center',
                  boxShadow: '0 12px 28px rgba(168, 84, 36, 0.45)',
                  transform: `scale(${0.7 + lockPop * 0.3})`,
                }}
              >
                <Lock size={32} color="#FAF8F3" strokeWidth={2.4} />
              </div>
            </div>

            <div
              style={{
                fontSize: 27,
                fontWeight: 700,
                color: '#F4F1EA',
                letterSpacing: '-0.01em',
              }}
            >
              Encrypted on your device
            </div>

            <div style={{ display: 'flex', gap: 8, opacity: 0.42 }}>
              {[72, 104, 58, 84].map((w, i) => (
                <div
                  key={i}
                  style={{
                    width: w,
                    height: 8,
                    borderRadius: 99,
                    backgroundColor: '#F4F1EA',
                  }}
                />
              ))}
            </div>
          </div>
        </div>
      </div>

      {/* Bottom Headline */}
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

interface EndpointProps {
  readonly x: number
  readonly intro: number
  readonly label: string
  /** How far the note has arrived, from 0 to 1. */
  readonly arrived: number
  readonly children: React.ReactNode
}

const Endpoint: React.FC<EndpointProps> = ({ x, intro, label, arrived, children }) => (
  <div
    style={{
      position: 'absolute',
      transform: `translate(${x}px, ${(1 - intro) * 24}px)`,
      opacity: intro,
    }}
  >
    {children}
    <div
      style={{
        position: 'absolute',
        top: 'calc(100% + 20px)',
        left: 0,
        right: 0,
        textAlign: 'center',
        fontSize: 20,
        fontWeight: 700,
        color: interpolateColors(arrived, [0, 1], [COLORS.inkSoft, COLORS.syncedGreen]),
      }}
    >
      {label}
    </div>
  </div>
)
