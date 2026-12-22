import type React from 'react'
import {
  AbsoluteFill,
  interpolate,
  spring,
  useCurrentFrame,
  useVideoConfig,
} from 'remotion'
import { BookOpen, FileText, Headphones, Laptop, Monitor, Smartphone, WifiOff, Check } from 'lucide-react'
import { COLORS, FONTS } from '../theme'
import { NumenLogo } from '../components/NumenLogo'

const CARD_W = 420
const CARD_H = 228
const CARD_RADIUS = 20
const CARD_PAD = 24

interface FileRow {
  icon: typeof BookOpen
  name: string
  tag: string
}

/**
 * Scene 1 (0.0s - 10.5s / 630 frames, synced to Halit VO1):
 * Three identical 420x228 Swiss-grid device cards with crisp 3-row file lists
 * (uniform 24px padding, vertically centered icons & single-line text, zero overlap).
 */
export const Scene1Hook: React.FC = () => {
  const frame = useCurrentFrame()
  const { fps } = useVideoConfig()

  const text1In = spring({ frame: frame - 10, fps, config: { damping: 18, stiffness: 120 } })
  const textSwap = interpolate(frame, [205, 228], [0, 1], {
    extrapolateLeft: 'clamp',
    extrapolateRight: 'clamp',
  })

  const snap = spring({ frame: frame - 375, fps, config: { damping: 16, stiffness: 95 } })
  const reveal = spring({ frame: frame - 465, fps, config: { damping: 16, stiffness: 108 } })
  const logoRing = interpolate(frame, [478, 565], [0, 1], {
    extrapolateLeft: 'clamp',
    extrapolateRight: 'clamp',
  })

  const exitOpacity = interpolate(frame, [608, 630], [1, 0], {
    extrapolateLeft: 'clamp',
    extrapolateRight: 'clamp',
  })

  const devicesOpacity = interpolate(reveal, [0, 0.7], [1, 0], {
    extrapolateLeft: 'clamp',
    extrapolateRight: 'clamp',
  })

  // Center-to-center distance: 500px (80px gap) -> 468px (48px gap). Never overlaps.
  const stepX = interpolate(snap, [0, 1], [500, 468])
  const beamProgress = interpolate(frame, [382, 422], [0, 1], {
    extrapolateLeft: 'clamp',
    extrapolateRight: 'clamp',
  })
  const syncedNow = snap > 0.48

  const laptopRows: FileRow[] = [
    { icon: BookOpen, name: 'Thermodynamics & Info.pdf', tag: 'PDF' },
    { icon: BookOpen, name: 'Feynman Lectures Vol. I.epub', tag: 'EPUB' },
    { icon: Headphones, name: 'Lecture 4 — Entropy.mp3', tag: 'Audio' },
  ]

  const desktopRows: FileRow[] = [
    { icon: FileText, name: 'Shannon entropy.md', tag: 'Note' },
    { icon: FileText, name: "Maxwell's demon.md", tag: 'Note' },
    { icon: FileText, name: "Landauer's principle.md", tag: 'Note' },
  ]

  const phoneSyncedRows: FileRow[] = [
    { icon: BookOpen, name: 'Thermodynamics & Info.pdf', tag: 'PDF' },
    { icon: FileText, name: 'Shannon entropy.md', tag: 'Note' },
    { icon: Headphones, name: 'Lecture 4 — Entropy.mp3', tag: 'Audio' },
  ]

  const cards = [
    {
      key: 'laptop',
      x: -stepX,
      delay: 4,
      DeviceIcon: Laptop,
      device: 'Laptop',
      rows: laptopRows,
      offline: false,
    },
    {
      key: 'desktop',
      x: 0,
      delay: 10,
      DeviceIcon: Monitor,
      device: 'Desktop',
      rows: desktopRows,
      offline: false,
    },
    {
      key: 'phone',
      x: stepX,
      delay: 16,
      DeviceIcon: Smartphone,
      device: 'Phone',
      rows: syncedNow ? phoneSyncedRows : [],
      offline: !syncedNow,
    },
  ]

  const halfCard = CARD_W / 2
  const leftGapStart = -stepX + halfCard + 6
  const leftGapEnd = -halfCard - 6
  const rightGapStart = halfCard + 6
  const rightGapEnd = stepX - halfCard - 6

  return (
    <AbsoluteFill
      style={{
        opacity: exitOpacity,
        display: 'flex',
        flexDirection: 'column',
        alignItems: 'center',
        justifyContent: 'center',
        fontFamily: FONTS.sans,
      }}
    >
      {/* Devices Layer */}
      <div
        style={{
          position: 'absolute',
          inset: 0,
          display: 'flex',
          alignItems: 'center',
          justifyContent: 'center',
          opacity: devicesOpacity,
          transform: `scale(${interpolate(reveal, [0, 1], [1, 0.94])})`,
        }}
      >
        {/* Horizontal connector lines strictly inside the gaps */}
        <svg
          width={1600}
          height={120}
          viewBox="-800 -60 1600 120"
          style={{
            position: 'absolute',
            top: '38%',
            left: '50%',
            transform: 'translate(-50%, -50%)',
            overflow: 'visible',
          }}
        >
          <line
            x1={leftGapStart}
            y1={0}
            x2={leftGapEnd}
            y2={0}
            stroke="#D6CFC2"
            strokeWidth={2.5}
            strokeDasharray="6 6"
            opacity={1 - snap}
          />
          <line
            x1={rightGapStart}
            y1={0}
            x2={rightGapEnd}
            y2={0}
            stroke="#D6CFC2"
            strokeWidth={2.5}
            strokeDasharray="6 6"
            opacity={1 - snap}
          />
          <line
            x1={leftGapStart}
            y1={0}
            x2={leftGapStart + (leftGapEnd - leftGapStart) * beamProgress}
            y2={0}
            stroke={COLORS.terracotta}
            strokeWidth={3.5}
            strokeLinecap="round"
            opacity={snap}
          />
          <line
            x1={rightGapStart}
            y1={0}
            x2={rightGapStart + (rightGapEnd - rightGapStart) * beamProgress}
            y2={0}
            stroke={COLORS.terracotta}
            strokeWidth={3.5}
            strokeLinecap="round"
            opacity={snap}
          />
        </svg>

        {/* Three Identical 420x228 File-List Cards */}
        {cards.map((c) => {
          const enter = spring({
            frame: frame - c.delay,
            fps,
            config: { damping: 17, stiffness: 110 },
          })
          const DeviceIcon = c.DeviceIcon
          return (
            <div
              key={c.key}
              style={{
                position: 'absolute',
                top: '38%',
                left: '50%',
                width: CARD_W,
                height: CARD_H,
                padding: CARD_PAD,
                boxSizing: 'border-box',
                borderRadius: CARD_RADIUS,
                backgroundColor: c.offline ? 'rgba(255, 255, 255, 0.56)' : COLORS.paperElevated,
                border: c.offline
                  ? '1.5px dashed #CFC7B8'
                  : syncedNow
                    ? '1.5px solid rgba(46, 125, 79, 0.35)'
                    : `1.5px solid ${COLORS.paperBorder}`,
                boxShadow: c.offline
                  ? 'none'
                  : '0 20px 50px rgba(34, 30, 27, 0.08), 0 2px 8px rgba(34, 30, 27, 0.04)',
                display: 'flex',
                flexDirection: 'column',
                transform: `translate(-50%, -50%) translate(${c.x}px, ${(1 - enter) * 32}px)`,
                opacity: enter,
              }}
            >
              {/* Card Header */}
              <div
                style={{
                  display: 'flex',
                  alignItems: 'center',
                  justifyContent: 'space-between',
                  paddingBottom: 14,
                  marginBottom: 14,
                  borderBottom: '1px solid rgba(34, 30, 27, 0.08)',
                }}
              >
                <div style={{ display: 'flex', alignItems: 'center', gap: 9 }}>
                  <DeviceIcon size={18} color={c.offline ? COLORS.inkMuted : COLORS.inkSoft} />
                  <span
                    style={{
                      fontSize: 13,
                      fontWeight: 700,
                      letterSpacing: '0.09em',
                      textTransform: 'uppercase',
                      color: COLORS.inkMuted,
                    }}
                  >
                    {c.device}
                  </span>
                </div>

                {syncedNow ? (
                  <span
                    style={{
                      display: 'inline-flex',
                      alignItems: 'center',
                      gap: 5,
                      fontSize: 13,
                      fontWeight: 700,
                      color: COLORS.syncedGreen,
                    }}
                  >
                    <Check size={14} strokeWidth={3} />
                    Synced
                  </span>
                ) : (
                  <span style={{ fontSize: 13, fontWeight: 600, color: COLORS.inkMuted }}>
                    {c.offline ? 'Offline' : 'Local only'}
                  </span>
                )}
              </div>

              {/* Card Body: 3 evenly spaced single-line rows OR clean centered empty state */}
              {c.offline ? (
                <div
                  style={{
                    flex: 1,
                    display: 'flex',
                    flexDirection: 'column',
                    alignItems: 'center',
                    justifyContent: 'center',
                    gap: 8,
                    color: COLORS.inkMuted,
                  }}
                >
                  <WifiOff size={24} color={COLORS.inkMuted} strokeWidth={1.8} />
                  <div style={{ fontSize: 16, fontWeight: 600, color: COLORS.inkMuted }}>
                    Not on this device
                  </div>
                </div>
              ) : (
                <div
                  style={{
                    flex: 1,
                    display: 'flex',
                    flexDirection: 'column',
                    justifyContent: 'space-between',
                  }}
                >
                  {c.rows.map((row) => {
                    const RowIcon = row.icon
                    return (
                      <div
                        key={row.name}
                        style={{
                          display: 'flex',
                          alignItems: 'center',
                          justifyContent: 'space-between',
                          gap: 12,
                          height: 36,
                        }}
                      >
                        <div
                          style={{
                            display: 'flex',
                            alignItems: 'center',
                            gap: 12,
                            minWidth: 0,
                          }}
                        >
                          <RowIcon size={18} color={COLORS.terracotta} style={{ flexShrink: 0 }} />
                          <span
                            style={{
                              fontSize: 16,
                              fontWeight: 600,
                              color: COLORS.ink,
                              whiteSpace: 'nowrap',
                              overflow: 'hidden',
                              textOverflow: 'ellipsis',
                            }}
                          >
                            {row.name}
                          </span>
                        </div>
                        <span
                          style={{
                            fontSize: 12,
                            fontWeight: 600,
                            color: COLORS.inkMuted,
                            flexShrink: 0,
                          }}
                        >
                          {row.tag}
                        </span>
                      </div>
                    )
                  })}
                </div>
              )}
            </div>
          )
        })}

        {/* Bottom Kinetic Headlines */}
        <div
          style={{
            position: 'absolute',
            bottom: 140,
            left: 0,
            right: 0,
            textAlign: 'center',
            padding: '0 140px',
          }}
        >
          <div
            style={{
              position: 'absolute',
              inset: 0,
              display: 'flex',
              alignItems: 'center',
              justifyContent: 'center',
              opacity: text1In * (1 - textSwap),
              transform: `translateY(${(1 - text1In) * 24 - textSwap * 18}px)`,
            }}
          >
            <h1
              style={{
                fontSize: 64,
                fontWeight: 700,
                letterSpacing: '-0.03em',
                color: COLORS.ink,
                margin: 0,
                lineHeight: 1.16,
              }}
            >
              Your books are on your laptop.
              <br />
              Your notes are on <span style={{ color: COLORS.terracotta }}>another screen.</span>
            </h1>
          </div>

          <div
            style={{
              position: 'absolute',
              inset: 0,
              display: 'flex',
              alignItems: 'center',
              justifyContent: 'center',
              opacity: textSwap * Math.max(0, 1 - snap * 1.4),
              transform: `translateY(${(1 - textSwap) * 20}px)`,
            }}
          >
            <h1
              style={{
                fontSize: 64,
                fontWeight: 700,
                letterSpacing: '-0.03em',
                color: COLORS.ink,
                margin: 0,
                lineHeight: 1.16,
              }}
            >
              When an idea strikes,
              <br />
              your library <span style={{ color: COLORS.terracotta }}>isn&apos;t there.</span>
            </h1>
          </div>
        </div>
      </div>

      {/* Beat 3: Meet Numen Pro Reveal */}
      <div
        style={{
          display: 'flex',
          flexDirection: 'column',
          alignItems: 'center',
          gap: 30,
          opacity: reveal,
          transform: `scale(${0.92 + reveal * 0.08}) translateY(${(1 - reveal) * 28}px)`,
        }}
      >
        <NumenLogo size={136} ringProgress={logoRing} />
        <div style={{ textAlign: 'center' }}>
          <div
            style={{
              fontSize: 80,
              fontWeight: 700,
              letterSpacing: '-0.035em',
              color: COLORS.ink,
              lineHeight: 1.05,
            }}
          >
            Numen <span style={{ color: COLORS.terracotta }}>Pro</span>
          </div>
          <div
            style={{
              marginTop: 14,
              fontSize: 28,
              fontWeight: 500,
              color: COLORS.inkSoft,
              letterSpacing: '-0.01em',
            }}
          >
            Your vaults and your agent, on every device.
          </div>
        </div>
      </div>
    </AbsoluteFill>
  )
}
