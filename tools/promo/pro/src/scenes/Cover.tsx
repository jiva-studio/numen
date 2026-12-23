import type React from 'react'
import { AbsoluteFill, Img, staticFile } from 'remotion'
import shots from '../agentShots.json'
import { Backdrop } from '../components/Backdrop'
import { NumenLogo } from '../components/NumenLogo'
import { COLORS, FONTS } from '../theme'

export const WINDOW_SHADOW = `0 0 0 1.5px ${COLORS.paperBorder}, 0 36px 80px rgba(34, 30, 27, 0.2), 0 6px 18px rgba(34, 30, 27, 0.1)`
const PHONE_SHADOW = '0 36px 80px rgba(25, 23, 21, 0.32), 0 8px 20px rgba(25, 23, 21, 0.16)'

/** The still picture the site shows before the video plays; the play button lies over its middle. */
export const Cover: React.FC = () => (
  <AbsoluteFill style={{ fontFamily: FONTS.sans }}>
    <Backdrop />
    <Name top={64} size={96} plan="Pro" />
    <Devices left={270} top={222} width={1204} phone={366} />
  </AbsoluteFill>
)

interface NameProps {
  readonly top: number
  readonly size: number
  readonly plan?: string
}

export const Name: React.FC<NameProps> = ({ top, size, plan }) => (
  <div
    style={{
      position: 'absolute',
      top,
      width: '100%',
      display: 'flex',
      alignItems: 'center',
      justifyContent: 'center',
      gap: size * 0.3,
    }}
  >
    <NumenLogo size={size} ringProgress={0} />
    <div
      style={{
        fontSize: size,
        fontWeight: 700,
        letterSpacing: '-0.035em',
        lineHeight: 1,
        color: COLORS.ink,
      }}
    >
      Numen{plan !== undefined && <span style={{ color: COLORS.terracotta }}> {plan}</span>}
    </div>
  </div>
)

interface DevicesProps {
  readonly left: number
  readonly top: number
  readonly width: number
  readonly phone: number
}

const Devices: React.FC<DevicesProps> = ({ left, top, width, phone }) => {
  const { part, answer } = shots.window
  const scale = width / 1180
  const bezel = phone * 0.032
  return (
    <>
      <div
        style={{
          position: 'absolute',
          left,
          top,
          width,
          borderRadius: 18,
          overflow: 'hidden',
          boxShadow: WINDOW_SHADOW,
        }}
      >
        <Img
          src={staticFile('screens/agent/window.webp')}
          style={{ width: '100%', display: 'block' }}
        />
        <Img
          src={staticFile(`screens/agent/answer-${String(answer - 1).padStart(2, '0')}.webp`)}
          style={{
            position: 'absolute',
            left: part.x * scale,
            top: part.y * scale,
            width: part.width * scale,
            height: part.height * scale,
          }}
        />
      </div>
      <div
        style={{
          position: 'absolute',
          left: left + width - phone * 0.42,
          bottom: 1080 - top - width * 0.6271 - 46,
          width: phone,
          boxSizing: 'border-box',
          padding: bezel,
          borderRadius: phone * 0.13,
          backgroundColor: COLORS.darkSquircle,
          boxShadow: PHONE_SHADOW,
        }}
      >
        <Img
          src={staticFile(
            `screens/agent/added-${String(shots.phone.added - 1).padStart(2, '0')}.webp`,
          )}
          style={{ width: '100%', display: 'block', borderRadius: phone * 0.1 }}
        />
      </div>
    </>
  )
}
