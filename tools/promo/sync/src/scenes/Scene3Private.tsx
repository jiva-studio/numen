import type React from 'react'
import {
  AbsoluteFill,
  interpolate,
  interpolateColors,
  spring,
  useCurrentFrame,
  useVideoConfig,
} from 'remotion'
import { Lock, Laptop, Smartphone, ShieldCheck } from 'lucide-react'
import { COLORS, FONTS } from '../theme'
import { ChapterPill } from '../components/ChapterPill'

/**
 * Scene 3 (21.5s - 31.5s / 600 frames):
 * Smooth 3-stage encryption journey with ZERO overlap on Mac or Phone:
 * - Stage 1 (0 - 135f): Readable note sits cleanly beside Your Mac (x = -290px).
 * - Stage 2 (135 - 375f): Glides to center (x = 0), smoothly morphs colors/blur/lock into sealed dark capsule
 *   with a sweeping terracotta encryption wave -> "Not even we can read a single word."
 * - Stage 3 (375 - 575f): Glides beside Your Phone (x = +290px, NEVER overlapping Phone at +640px)
 *   and smoothly decrypts back into the readable note as Phone glows synced green!
 */
export const Scene3Private: React.FC = () => {
  const frame = useCurrentFrame()
  const { fps } = useVideoConfig()

  const intro = spring({ frame: frame - 8, fps, config: { damping: 18, stiffness: 110 } })

  // 3-stop horizontal choreography: -290 (beside Mac) -> 0 (center) -> +290 (beside Phone)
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

  // Card position stays strictly between -290 and +290 (devices are at -640 and +640)
  const cardX = interpolate(moveToCenter, [0, 1], [-290, 0]) + interpolate(moveToPhone, [0, 1], [0, 290])

  // Smooth color interpolation (never snaps!)
  const cardBg = interpolateColors(sealed, [0, 1], ['#FFFFFF', '#1F1C19'])
  const cardBorder = interpolateColors(sealed, [0, 1], ['#E5DFD3', '#A85424'])
  const noteBlur = interpolate(sealed, [0, 0.6], [0, 10], { extrapolateRight: 'clamp' })

  const pathProgress = moveToCenter * 0.5 + moveToPhone * 0.5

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
        {/* Horizontal path spanning between far-left Mac (-640) and far-right Phone (+640) */}
        <svg width={1500} height={120} style={{ position: 'absolute' }}>
          <line
            x1={160}
            y1={60}
            x2={1340}
            y2={60}
            stroke={COLORS.paperBorder}
            strokeWidth={3}
            strokeDasharray="8 10"
          />
          <line
            x1={160}
            y1={60}
            x2={160 + 1180 * pathProgress}
            y2={60}
            stroke={COLORS.terracotta}
            strokeWidth={3.5}
            strokeLinecap="round"
            opacity={0.75}
          />
        </svg>

        {/* Left endpoint: Your Mac at -640px (96px icon centered on exact y=50% axis; label positioned below) */}
        <div
          style={{
            position: 'absolute',
            transform: 'translateX(-640px)',
            width: 96,
            height: 96,
            display: 'flex',
            alignItems: 'center',
            justifyContent: 'center',
            opacity: intro,
          }}
        >
          <div
            style={{
              width: 96,
              height: 96,
              borderRadius: 24,
              backgroundColor: COLORS.paperElevated,
              border: `2px solid ${COLORS.paperBorder}`,
              boxShadow: '0 16px 36px rgba(34, 30, 27, 0.08)',
              display: 'flex',
              alignItems: 'center',
              justifyContent: 'center',
            }}
          >
            <Laptop size={40} color={COLORS.ink} />
          </div>
          <span
            style={{
              position: 'absolute',
              top: 112,
              whiteSpace: 'nowrap',
              fontSize: 17,
              fontWeight: 700,
              color: COLORS.inkSoft,
            }}
          >
            Your Mac
          </span>
        </div>

        {/* Right endpoint: Your Phone at +640px (96px icon centered on exact y=50% axis; label positioned below) */}
        <div
          style={{
            position: 'absolute',
            transform: 'translateX(640px)',
            width: 96,
            height: 96,
            display: 'flex',
            alignItems: 'center',
            justifyContent: 'center',
            opacity: intro,
          }}
        >
          <div
            style={{
              width: 96,
              height: 96,
              borderRadius: 24,
              backgroundColor: COLORS.paperElevated,
              border: decryptT > 0.4
                ? `2px solid rgba(46, 125, 79, 0.5)`
                : `2px solid ${COLORS.paperBorder}`,
              boxShadow: decryptT > 0.4
                ? '0 16px 38px rgba(46, 125, 79, 0.16)'
                : '0 16px 36px rgba(34, 30, 27, 0.08)',
              display: 'flex',
              alignItems: 'center',
              justifyContent: 'center',
            }}
          >
            <Smartphone size={40} color={decryptT > 0.4 ? COLORS.syncedGreen : COLORS.ink} />
          </div>
          <span
            style={{
              position: 'absolute',
              top: 112,
              whiteSpace: 'nowrap',
              fontSize: 17,
              fontWeight: 700,
              color: decryptT > 0.4 ? COLORS.syncedGreen : COLORS.inkSoft,
            }}
          >
            Your Phone
          </span>
        </div>

        {/* Traveling Note Card (420px wide -> edges at -500..-80, -210..+210, +80..+500 -> ZERO overlap with ±640!) */}
        <div
          style={{
            position: 'relative',
            width: 420,
            padding: '32px 34px',
            borderRadius: 28,
            backgroundColor: cardBg,
            border: `2px solid ${cardBorder}`,
            boxShadow: `0 30px 72px rgba(25, 23, 21, ${interpolate(sealed, [0, 1], [0.11, 0.30])})`,
            transform: `translateX(${cardX}px) scale(${0.94 + intro * 0.06})`,
            opacity: intro,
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
                  fontSize: 13,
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
                fontSize: 25,
                fontWeight: 700,
                color: COLORS.ink,
                letterSpacing: '-0.02em',
                marginBottom: 12,
              }}
            >
              Entropy as missing information
            </div>
            <div
              style={{
                fontSize: 17,
                lineHeight: 1.5,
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
              padding: 28,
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
                fontSize: 22,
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
