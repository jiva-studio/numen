import React from 'react'
import {
  AbsoluteFill,
  interpolate,
  spring,
  useCurrentFrame,
  useVideoConfig,
} from 'remotion'
import { KeyRound } from 'lucide-react'
import { COLORS, FONTS } from '../theme'
import { ChapterPill } from '../components/ChapterPill'

const RECOVERY_WORDS = [
  'orbit', 'velvet', 'cedar', 'lantern',
  'harbor', 'quartz', 'meadow', 'compass',
  'ember', 'canyon', 'ribbon', 'solstice',
]

/**
 * Scene 4 (34.0s - 45.0s / 660 frames):
 * Zero personal data:
 * - Clean editorial "No email · No password · No profile" statement
 * - 12 Recovery Words card centered with tight vertical balance
 * - Headline: "Private by design."
 */
export const Scene4ZeroData: React.FC = () => {
  const frame = useCurrentFrame()
  const { fps } = useVideoConfig()

  const intro = spring({ frame: frame - 6, fps, config: { damping: 18, stiffness: 110 } })
  const cardIn = spring({ frame: frame - 52, fps, config: { damping: 16, stiffness: 100 } })
  const headlineIn = spring({ frame: frame - 110, fps, config: { damping: 18, stiffness: 110 } })

  const exitOpacity = interpolate(frame, [635, 660], [1, 0], {
    extrapolateLeft: 'clamp',
    extrapolateRight: 'clamp',
  })

  const statements = ['No email', 'No password', 'No profile']

  return (
    <AbsoluteFill
      style={{
        opacity: exitOpacity,
        fontFamily: FONTS.sans,
      }}
    >
      {/* Top badge + subtle subordinate subtitle */}
      <div
        style={{
          position: 'absolute',
          top: 68,
          left: 0,
          right: 0,
          display: 'flex',
          flexDirection: 'column',
          alignItems: 'center',
          gap: 16,
          opacity: intro,
          transform: `translateY(${(1 - intro) * 16}px)`,
        }}
      >
        <ChapterPill label="03 · Zero Personal Data" />

        <div style={{ display: 'flex', alignItems: 'center', gap: 18 }}>
          {statements.map((text, i) => {
            const s = spring({
              frame: frame - (12 + i * 10),
              fps,
              config: { damping: 17, stiffness: 120 },
            })
            return (
              <React.Fragment key={text}>
                <span
                  style={{
                    fontSize: 21,
                    fontWeight: 500,
                    letterSpacing: '-0.01em',
                    color: COLORS.inkSoft,
                    opacity: s,
                    transform: `translateY(${(1 - s) * 10}px)`,
                    display: 'inline-block',
                  }}
                >
                  {text}
                </span>
                {i < statements.length - 1 && (
                  <span style={{ fontSize: 18, color: COLORS.terracotta, opacity: s * 0.7 }}>·</span>
                )}
              </React.Fragment>
            )
          })}
        </div>
      </div>

      {/* Center: Larger, richer 12 Recovery Words Card */}
      <div
        style={{
          position: 'absolute',
          top: 315,
          left: 0,
          right: 0,
          display: 'flex',
          justifyContent: 'center',
          opacity: cardIn,
          transform: `translateY(${(1 - cardIn) * 30}px) scale(${0.95 + cardIn * 0.05})`,
        }}
      >
        <div
          style={{
            width: 1180,
            boxSizing: 'border-box',
            padding: '34px 36px 36px',
            borderRadius: 28,
            backgroundColor: COLORS.paperElevated,
            border: `1.5px solid ${COLORS.paperBorder}`,
            boxShadow: '0 32px 76px rgba(34, 30, 27, 0.11), 0 6px 20px rgba(34, 30, 27, 0.05)',
          }}
        >
          <div
            style={{
              display: 'flex',
              alignItems: 'center',
              justifyContent: 'space-between',
              marginBottom: 28,
            }}
          >
            <div style={{ display: 'flex', alignItems: 'center', gap: 18 }}>
              <div
                style={{
                  width: 60,
                  height: 60,
                  borderRadius: 17,
                  backgroundColor: COLORS.terracottaSoft,
                  display: 'flex',
                  alignItems: 'center',
                  justifyContent: 'center',
                }}
              >
                <KeyRound size={30} color={COLORS.terracotta} />
              </div>
              <div>
                <div style={{ fontSize: 31, fontWeight: 700, color: COLORS.ink, letterSpacing: '-0.015em' }}>
                  Just your 12 private recovery words
                </div>
                <div style={{ fontSize: 20, color: COLORS.inkMuted, marginTop: 3 }}>
                  Your only key — stored nowhere else, not even with us
                </div>
              </div>
            </div>
          </div>

          <div
            style={{
              display: 'grid',
              gridTemplateColumns: 'repeat(4, 1fr)',
              gap: 14,
            }}
          >
            {RECOVERY_WORDS.map((word, idx) => {
              const wSpring = spring({
                frame: frame - (66 + idx * 4),
                fps,
                config: { damping: 16, stiffness: 140 },
              })
              return (
                <div
                  key={word}
                  style={{
                    display: 'flex',
                    alignItems: 'center',
                    gap: 12,
                    padding: '20px 24px',
                    borderRadius: 16,
                    backgroundColor: COLORS.paper,
                    border: `1px solid ${COLORS.paperBorder}`,
                    opacity: wSpring,
                    transform: `translateY(${(1 - wSpring) * 12}px)`,
                  }}
                >
                  <span
                    style={{
                      fontFamily: FONTS.mono,
                      fontSize: 17,
                      fontWeight: 600,
                      color: COLORS.inkMuted,
                      width: 30,
                    }}
                  >
                    {idx + 1}.
                  </span>
                  <span
                    style={{
                      fontFamily: FONTS.mono,
                      fontSize: 25,
                      fontWeight: 600,
                      color: COLORS.ink,
                    }}
                  >
                    {word}
                  </span>
                </div>
              )
            })}
          </div>
        </div>
      </div>

      {/* Bottom Headline (tighter balanced rhythm) */}
      <div
        style={{
          position: 'absolute',
          bottom: 105,
          left: 0,
          right: 0,
          textAlign: 'center',
          padding: '0 160px',
          opacity: headlineIn,
          transform: `translateY(${(1 - headlineIn) * 22}px)`,
        }}
      >
        <h2
          style={{
            fontSize: 60,
            fontWeight: 700,
            letterSpacing: '-0.03em',
            color: COLORS.ink,
            margin: 0,
            lineHeight: 1.15,
          }}
        >
          Private{' '}
          <span style={{ color: COLORS.terracotta }}>by design.</span>
        </h2>
        <div
          style={{
            marginTop: 14,
            fontSize: 22,
            fontWeight: 500,
            color: COLORS.inkSoft,
          }}
        >
          Zero tracking. Zero personal data collected.
        </div>
      </div>
    </AbsoluteFill>
  )
}
