import type React from 'react'
import { AbsoluteFill, interpolate, spring, useCurrentFrame, useVideoConfig } from 'remotion'
import {
  BookOpen,
  FileText,
  Headphones,
  Laptop,
  Monitor,
  Smartphone,
  WifiOff,
  Check,
} from 'lucide-react'
import { COLORS, FONTS } from '../theme'
import { NumenLogo } from '../components/NumenLogo'

const CARD_W = 560
const CARD_H = 392
const CARD_RADIUS = 24
const CARD_PAD = 32
/** The header covers the padding of the card up to its border. */
const HEADER_EDGE = 1.5 - CARD_PAD
/** From the middle of one card to the middle of the next. */
const CARD_STEP = 620
const GAP_START = CARD_W / 2
const GAP_END = CARD_STEP - CARD_W / 2

/** The frames the sync runs at: the line to the desktop, the line to the phone, then the files on the phone. */
const FIRST_LINE = [438, 464] as const
const SECOND_LINE = [462, 488] as const
const PHONE_FILES_FROM = 484
const PHONE_FILE_STEP = 12

const CARD_LAYER = { position: 'absolute', inset: 0, borderRadius: CARD_RADIUS } as const

const getEasedProgress = (progress: number) =>
  progress < 0.5 ? 4 * progress ** 3 : 1 - (2 - 2 * progress) ** 3 / 2

const EASED = {
  easing: getEasedProgress,
  extrapolateLeft: 'clamp',
  extrapolateRight: 'clamp',
} as const

interface FileRow {
  icon: typeof BookOpen
  name: string
  tag: string
}

/** Three devices with their own files, the sync that joins them, and the name of the product. */
export const Scene1Hook: React.FC = () => {
  const frame = useCurrentFrame()
  const { fps } = useVideoConfig()

  const text1In = spring({ frame: frame - 10, fps, config: { damping: 18, stiffness: 120 } })
  const textSwap = interpolate(frame, [205, 228], [0, 1], {
    extrapolateLeft: 'clamp',
    extrapolateRight: 'clamp',
  })

  const synced = interpolate(frame, FIRST_LINE, [0, 1], EASED)
  const connected = interpolate(frame, SECOND_LINE, [0, 1], EASED)
  const filled = interpolate(frame, [PHONE_FILES_FROM - 8, PHONE_FILES_FROM + 10], [0, 1], EASED)
  const headlineOut = interpolate(frame, [462, 482], [0, 1], EASED)
  const reveal = spring({ frame: frame - 555, fps, config: { damping: 16, stiffness: 108 } })
  const logoRing = interpolate(frame, [568, 655], [0, 1], {
    extrapolateLeft: 'clamp',
    extrapolateRight: 'clamp',
  })

  const exitOpacity = interpolate(frame, [698, 720], [1, 0], {
    extrapolateLeft: 'clamp',
    extrapolateRight: 'clamp',
  })

  const devicesOpacity = interpolate(reveal, [0, 0.7], [1, 0], {
    extrapolateLeft: 'clamp',
    extrapolateRight: 'clamp',
  })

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

  const phoneRows: FileRow[] = [
    { icon: BookOpen, name: 'Thermodynamics & Info.pdf', tag: 'PDF' },
    { icon: FileText, name: 'Shannon entropy.md', tag: 'Note' },
    { icon: Headphones, name: 'Lecture 4 — Entropy.mp3', tag: 'Audio' },
  ]

  const cards = [
    {
      key: 'laptop',
      x: -CARD_STEP,
      delay: 4,
      DeviceIcon: Laptop,
      device: 'Laptop',
      rows: laptopRows,
      synced,
    },
    {
      key: 'desktop',
      x: 0,
      delay: 10,
      DeviceIcon: Monitor,
      device: 'Desktop',
      rows: desktopRows,
      synced,
    },
    {
      key: 'phone',
      x: CARD_STEP,
      delay: 16,
      DeviceIcon: Smartphone,
      device: 'Phone',
      rows: phoneRows,
      synced: filled,
    },
  ]
  const lines = [
    { key: 'desktop', x: -CARD_STEP, drawn: synced },
    { key: 'phone', x: 0, drawn: connected },
  ]
  const linesIn = interpolate(frame, [34, 54], [0, 1], EASED)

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
        <svg
          width={1600}
          height={120}
          viewBox="-800 -60 1600 120"
          style={{
            position: 'absolute',
            top: '39%',
            left: '50%',
            transform: 'translate(-50%, -50%)',
            overflow: 'visible',
            opacity: linesIn,
          }}
        >
          {lines.map(({ key, x, drawn }) => (
            <g key={key}>
              <line
                x1={x + GAP_START + (GAP_END - GAP_START) * drawn}
                x2={x + GAP_END}
                y1={0}
                y2={0}
                stroke="#8FA08E"
                strokeWidth={3}
                strokeDasharray="6 6"
              />
              <line
                x1={x + GAP_START}
                x2={x + GAP_START + (GAP_END - GAP_START) * drawn}
                y1={0}
                y2={0}
                stroke={COLORS.terracotta}
                strokeWidth={4}
              />
            </g>
          ))}
        </svg>

        {cards.map((c) => {
          const enter = spring({
            frame: frame - c.delay,
            fps,
            config: { damping: 17, stiffness: 110 },
          })
          const { DeviceIcon } = c
          const isPhone = c.key === 'phone'
          return (
            <div
              key={c.key}
              style={{
                position: 'absolute',
                top: '39%',
                left: '50%',
                width: CARD_W,
                height: CARD_H,
                transform: `translate(-50%, -50%) translate(${c.x}px, ${(1 - enter) * 32}px)`,
                opacity: enter,
              }}
            >
              {isPhone && (
                <div
                  style={{
                    ...CARD_LAYER,
                    backgroundColor: '#F3F1E9',
                    border: '1.5px dashed #A9B2A3',
                    opacity: 1 - filled,
                  }}
                />
              )}
              <div
                style={{
                  ...CARD_LAYER,
                  backgroundColor: COLORS.paperElevated,
                  border: `1.5px solid ${COLORS.paperBorder}`,
                  boxShadow: '0 20px 50px rgba(34, 30, 27, 0.08), 0 2px 8px rgba(34, 30, 27, 0.04)',
                  opacity: isPhone ? filled : 1,
                }}
              />
              <div
                style={{
                  ...CARD_LAYER,
                  border: '1.5px solid rgba(46, 125, 79, 0.35)',
                  opacity: c.synced,
                }}
              />

              <div
                style={{
                  position: 'relative',
                  height: '100%',
                  boxSizing: 'border-box',
                  padding: CARD_PAD,
                  display: 'flex',
                  flexDirection: 'column',
                }}
              >
                <div
                  style={{
                    display: 'flex',
                    alignItems: 'center',
                    gap: 12,
                    margin: `${HEADER_EDGE}px ${HEADER_EDGE}px 18px`,
                    padding: `20px ${CARD_PAD}px`,
                    borderRadius: `${CARD_RADIUS - 2}px ${CARD_RADIUS - 2}px 0 0`,
                    backgroundColor: COLORS.cardHeader,
                    fontSize: 19,
                    fontWeight: 700,
                    color: COLORS.inkSoft,
                  }}
                >
                  <DeviceIcon size={27} color={COLORS.inkSoft} />
                  <span style={{ letterSpacing: '0.09em', textTransform: 'uppercase' }}>
                    {c.device}
                  </span>
                  <span style={{ position: 'relative', marginLeft: 'auto' }}>
                    <span style={{ opacity: 1 - c.synced }}>
                      {isPhone ? 'Offline' : 'Local only'}
                    </span>
                    <span
                      style={{
                        position: 'absolute',
                        right: 0,
                        top: 0,
                        display: 'inline-flex',
                        alignItems: 'center',
                        gap: 6,
                        color: COLORS.syncedGreen,
                        opacity: c.synced,
                      }}
                    >
                      <Check size={18} strokeWidth={3} />
                      Synced
                    </span>
                  </span>
                </div>

                <div
                  style={{
                    position: 'relative',
                    flex: 1,
                    display: 'flex',
                    flexDirection: 'column',
                    justifyContent: 'space-between',
                  }}
                >
                  {isPhone && (
                    <div
                      style={{
                        position: 'absolute',
                        inset: 0,
                        display: 'flex',
                        flexDirection: 'column',
                        alignItems: 'center',
                        justifyContent: 'center',
                        gap: 12,
                        fontSize: 24,
                        fontWeight: 600,
                        color: COLORS.inkMuted,
                        opacity: 1 - filled,
                      }}
                    >
                      <WifiOff size={40} strokeWidth={1.8} />
                      Not on this device
                    </div>
                  )}
                  {c.rows.map((row, index) => {
                    const RowIcon = row.icon
                    const arrived = isPhone
                      ? spring({
                          frame: frame - PHONE_FILES_FROM - 6 - index * PHONE_FILE_STEP,
                          fps,
                          config: { damping: 20, stiffness: 140 },
                        })
                      : 1
                    return (
                      <div
                        key={row.name}
                        style={{
                          display: 'flex',
                          alignItems: 'center',
                          gap: 15,
                          height: 60,
                          whiteSpace: 'nowrap',
                          opacity: arrived,
                          transform: `translateX(${(1 - arrived) * -28}px)`,
                        }}
                      >
                        <RowIcon size={28} color={COLORS.terracotta} style={{ flexShrink: 0 }} />
                        <span style={{ fontSize: 24, fontWeight: 600, color: COLORS.ink }}>
                          {row.name}
                        </span>
                        <span
                          style={{
                            marginLeft: 'auto',
                            fontSize: 18,
                            fontWeight: 600,
                            color: COLORS.inkMuted,
                          }}
                        >
                          {row.tag}
                        </span>
                      </div>
                    )
                  })}
                </div>
              </div>
            </div>
          )
        })}

        {/* Bottom Kinetic Headlines */}
        <div
          style={{
            position: 'absolute',
            bottom: 292,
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
              opacity: textSwap * (1 - headlineOut),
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
          gap: 42,
          opacity: reveal,
          transform: `scale(${0.92 + reveal * 0.08}) translateY(${(1 - reveal) * 28}px)`,
        }}
      >
        <NumenLogo size={220} ringProgress={logoRing} />
        <div style={{ textAlign: 'center' }}>
          <div
            style={{
              fontSize: 124,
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
              marginTop: 20,
              fontSize: 38,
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
