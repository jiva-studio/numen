import type React from 'react'
import {
  AbsoluteFill,
  interpolate,
  interpolateColors,
  spring,
  useCurrentFrame,
  useVideoConfig,
} from 'remotion'
import { Laptop, Lock, ShieldCheck, Smartphone } from 'lucide-react'
import { COLORS, FONTS } from '../theme'
import { ChapterPill } from '../components/ChapterPill'
import { DeviceCard } from '../components/DeviceCard'

const DEVICE_WIDTH = 400
const CARD_WIDTH = 570
/** The inner edges of the devices, from the middle of the picture. */
const LAPTOP_EDGE = -480
const PHONE_EDGE = 480
const GAP = 34
const NOTES = ["Maxwell's demon.md", "Landauer's principle.md", 'Shannon entropy.md']

const LAPTOP_X = LAPTOP_EDGE - DEVICE_WIDTH / 2
const PHONE_X = PHONE_EDGE + DEVICE_WIDTH / 2
const CARD_START = LAPTOP_EDGE + GAP + CARD_WIDTH / 2
const CARD_END = PHONE_EDGE - GAP - CARD_WIDTH / 2
/** The last line of a device card, from its middle: the note comes out of it and goes into it. */
const ROW_Y = 78
const ROW_SCALE = 0.3

const LEAVES_AT = 34
const ENTERS_AT = 466

/** A note leaves the laptop, travels sealed, and opens again at the phone. */
export const Scene3Private: React.FC = () => {
  const frame = useCurrentFrame()
  const { fps } = useVideoConfig()

  const intro = spring({ frame: frame - 8, fps, config: { damping: 18, stiffness: 110 } })

  const leave = spring({ frame: frame - LEAVES_AT, fps, config: { damping: 24, stiffness: 60 } })
  const enter = spring({ frame: frame - ENTERS_AT, fps, config: { damping: 24, stiffness: 70 } })
  const arrived = interpolate(frame, [ENTERS_AT + 24, ENTERS_AT + 44], [0, 1], {
    extrapolateLeft: 'clamp',
    extrapolateRight: 'clamp',
  })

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

  const riding = interpolate(frame, [LEAVES_AT, ENTERS_AT], [CARD_START, CARD_END], {
    extrapolateLeft: 'clamp',
    extrapolateRight: 'clamp',
  })
  const inRow = 1 - leave + enter
  const cardX = LAPTOP_X * (1 - leave) + riding * (leave - enter) + PHONE_X * enter
  const cardOpacity = interpolate(inRow, [0.6, 0.92], [1, 0], {
    extrapolateLeft: 'clamp',
    extrapolateRight: 'clamp',
  })

  // Smooth color interpolation (never snaps!)
  const cardBg = interpolateColors(sealed, [0, 1], ['#FFFFFF', '#1F1C19'])
  const cardBorder = interpolateColors(sealed, [0, 1], ['#E5DFD3', '#A85424'])
  const noteBlur = interpolate(sealed, [0, 0.6], [0, 10], { extrapolateRight: 'clamp' })

  const lineEnd = Math.min(Math.max(cardX, LAPTOP_EDGE), PHONE_EDGE)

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
            x2={lineEnd}
            stroke={COLORS.terracotta}
            strokeWidth={4}
          />
        </svg>

        <Endpoint x={LAPTOP_X} intro={intro}>
          <DeviceCard width={DEVICE_WIDTH} icon={Laptop} device="Your Mac" notes={NOTES} arrived={1} />
        </Endpoint>
        <Endpoint x={PHONE_X} intro={intro}>
          <DeviceCard
            width={DEVICE_WIDTH}
            icon={Smartphone}
            device="Your Phone"
            notes={NOTES}
            arrived={arrived}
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
            transform: `translate(${cardX}px, ${ROW_Y * inRow}px) scale(${1 - (1 - ROW_SCALE) * inRow})`,
            opacity: cardOpacity,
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
  readonly children: React.ReactNode
}

const Endpoint: React.FC<EndpointProps> = ({ x, intro, children }) => (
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
