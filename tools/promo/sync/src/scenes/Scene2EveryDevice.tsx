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
import { Check, RefreshCw } from 'lucide-react'
import { COLORS, FONTS } from '../theme'
import { ChapterPill } from '../components/ChapterPill'

/**
 * Scene 2 (8.5s - 21.5s / 780 frames):
 * - Beat 1 (0 - 235f): Smooth camera ZOOM-IN right onto the top-right Sync indicator of the Mac window
 *   so the viewer unmistakably sees "Syncing…" spin and snap into green "✓ Synced" with a green pulse ring!
 * - Beat 2 (235 - 780f): Camera smoothly pulls back from the zoomed-in Sync pill and fans out into
 *   the 3-device Numen Sync stage: macOS + Windows & Linux + iPhone.
 */
export const Scene2EveryDevice: React.FC = () => {
  const frame = useCurrentFrame()
  const { fps } = useVideoConfig()

  const intro = spring({ frame: frame - 6, fps, config: { damping: 18, stiffness: 110 } })

  // Smooth staggered reveal: Mac enters first, Sync completes with a crisp ripple, then PC & Phone glide in
  const isSynced = frame >= 95
  const syncSnap = spring({ frame: frame - 95, fps, config: { damping: 12, stiffness: 165 } })

  // Fan out smoothly into the 3-device stage (no camera zoom)
  const fanOut = spring({ frame: frame - 140, fps, config: { damping: 17, stiffness: 82 } })
  const pcIn = spring({ frame: frame - 185, fps, config: { damping: 16, stiffness: 95 } })
  const phoneIn = spring({ frame: frame - 225, fps, config: { damping: 16, stiffness: 95 } })

  const exitOpacity = interpolate(frame, [755, 780], [1, 0], {
    extrapolateLeft: 'clamp',
    extrapolateRight: 'clamp',
  })

  // Mac window placement inside the stage
  const macWidth = interpolate(fanOut, [0, 1], [1080, 820])
  const macX = interpolate(fanOut, [0, 1], [0, -290])
  const macY = interpolate(fanOut, [0, 1], [25, -105])

  const floatA = Math.sin(frame / 45) * 4 * fanOut
  const floatB = Math.cos(frame / 50) * 5 * fanOut

  return (
    <AbsoluteFill
      style={{
        opacity: exitOpacity,
        fontFamily: FONTS.sans,
      }}
    >
      {/* Top header visible right from the start */}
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
          zIndex: 10,
        }}
      >
        <ChapterPill label="01 · Every Device" />
        <div
          style={{
            fontSize: 42,
            fontWeight: 700,
            letterSpacing: '-0.03em',
            color: COLORS.ink,
          }}
        >
          Pick up right where you left off.
        </div>
      </div>

      {/* Stage (calm wide framing, no camera zoom) */}
      <div
        style={{
          position: 'absolute',
          inset: 0,
          display: 'flex',
          alignItems: 'center',
          justifyContent: 'center',
          paddingTop: 110,
        }}
      >
        {/* 1. Mac Window */}
        <div
          style={{
            position: 'absolute',
            width: macWidth,
            borderRadius: 18,
            backgroundColor: COLORS.paperElevated,
            border: `1.5px solid ${COLORS.paperBorder}`,
            boxShadow: '0 32px 72px rgba(34, 30, 27, 0.16), 0 6px 18px rgba(34, 30, 27, 0.08)',
            transform: `translate(${macX}px, ${macY + floatA}px) scale(${0.95 + intro * 0.05})`,
            opacity: intro,
            zIndex: 2,
          }}
        >
          <div style={{ borderRadius: 16.5, overflow: 'hidden' }}>
            <Img
              src={staticFile('screens/sync-mac-light.webp')}
              style={{ width: '100%', display: 'block' }}
            />
          </div>

          {/* Crisp Sync status pill fitted strictly inside the Mac titlebar */}
          <div
            style={{
              position: 'absolute',
              top: 4,
              right: 8,
              height: 21,
              minWidth: 88,
              display: 'inline-flex',
              alignItems: 'center',
              justifyContent: 'center',
              gap: 5,
              padding: '0 10px',
              borderRadius: 999,
              backgroundColor: isSynced ? '#E4F4EA' : '#F4EFE6',
              border: isSynced
                ? '1px solid rgba(46, 125, 79, 0.35)'
                : '1px solid rgba(168, 84, 36, 0.32)',
              transform: `scale(${isSynced ? 0.96 + syncSnap * 0.04 : 1})`,
            }}
          >
            {isSynced ? (
              <Check size={11} color={COLORS.syncedGreen} strokeWidth={3} />
            ) : (
              <RefreshCw
                size={11}
                color={COLORS.terracotta}
                style={{ transform: `rotate(${frame * 6}deg)` }}
              />
            )}
            <span
              style={{
                fontSize: 11,
                fontWeight: 700,
                lineHeight: 1,
                color: isSynced ? COLORS.syncedGreen : COLORS.terracotta,
              }}
            >
              {isSynced ? 'Synced' : 'Syncing…'}
            </span>
          </div>

          {/* Device label tag */}
          <div
            style={{
              position: 'absolute',
              bottom: 14,
              left: 16,
              padding: '5px 12px',
              borderRadius: 8,
              backgroundColor: 'rgba(25, 23, 21, 0.78)',
              color: '#F4F1EA',
              fontSize: 13,
              fontWeight: 600,
              letterSpacing: '0.04em',
              opacity: fanOut,
            }}
          >
            macOS
          </div>
        </div>

        {/* 2. Windows / PC Window */}
        <div
          style={{
            position: 'absolute',
            width: 740,
            borderRadius: 18,
            overflow: 'hidden',
            backgroundColor: COLORS.paperElevated,
            border: `1.5px solid ${COLORS.paperBorder}`,
            boxShadow: '0 32px 72px rgba(34, 30, 27, 0.18), 0 8px 20px rgba(34, 30, 27, 0.09)',
            transform: `translate(${-140 + (1 - pcIn) * 80}px, ${140 + (1 - pcIn) * 70 - floatA * 0.8}px) scale(${0.92 + pcIn * 0.08})`,
            opacity: pcIn,
            zIndex: 3,
          }}
        >
          <Img
            src={staticFile('screens/sync-note-plex-windows-light.webp')}
            style={{ width: '100%', display: 'block' }}
          />
          <div
            style={{
              position: 'absolute',
              bottom: 14,
              left: 16,
              padding: '5px 12px',
              borderRadius: 8,
              backgroundColor: 'rgba(25, 23, 21, 0.78)',
              color: '#F4F1EA',
              fontSize: 13,
              fontWeight: 600,
              letterSpacing: '0.04em',
            }}
          >
            Windows &amp; Linux
          </div>
        </div>

        {/* 3. Phone Frame */}
        <div
          style={{
            position: 'absolute',
            width: 340,
            padding: 12,
            borderRadius: 46,
            backgroundColor: '#191715',
            boxShadow: '0 36px 80px rgba(25, 23, 21, 0.28), 0 8px 20px rgba(25, 23, 21, 0.14)',
            transform: `translate(${520 + (1 - phoneIn) * 90}px, ${35 + (1 - phoneIn) * 50 + floatB}px) scale(${0.92 + phoneIn * 0.08})`,
            opacity: phoneIn,
            zIndex: 4,
          }}
        >
          <div
            style={{
              position: 'absolute',
              top: 20,
              left: '50%',
              transform: 'translateX(-50%)',
              width: 90,
              height: 20,
              borderRadius: 999,
              backgroundColor: '#191715',
              zIndex: 5,
            }}
          />
          <div
            style={{
              borderRadius: 34,
              overflow: 'hidden',
              backgroundColor: COLORS.paper,
            }}
          >
            <Img
              src={staticFile('screens/sync-note-phone-light.webp')}
              style={{ width: '100%', display: 'block' }}
            />
          </div>
        </div>
      </div>

      {/* Bottom tagline bar */}
      <div
        style={{
          position: 'absolute',
          bottom: 34,
          left: 0,
          right: 0,
          display: 'flex',
          justifyContent: 'center',
          opacity: phoneIn,
          transform: `translateY(${(1 - phoneIn) * 14}px)`,
          zIndex: 10,
        }}
      >
        <div
          style={{
            display: 'inline-flex',
            alignItems: 'center',
            gap: 24,
            padding: '12px 28px',
            borderRadius: 999,
            backgroundColor: 'rgba(255, 255, 255, 0.88)',
            border: `1px solid ${COLORS.paperBorder}`,
            boxShadow: '0 10px 30px rgba(34, 30, 27, 0.07)',
            fontSize: 18,
            fontWeight: 600,
            color: COLORS.inkSoft,
          }}
        >
          <span>Every note</span>
          <span style={{ color: COLORS.terracotta }}>•</span>
          <span>Every file</span>
          <span style={{ color: COLORS.terracotta }}>•</span>
          <span style={{ color: COLORS.ink, fontWeight: 700 }}>No device limit</span>
        </div>
      </div>
    </AbsoluteFill>
  )
}
