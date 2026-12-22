import type React from 'react'
import { AbsoluteFill, Img, staticFile } from 'remotion'
import shots from '../agentShots.json'
import { Backdrop } from '../components/Backdrop'
import { NumenLogo } from '../components/NumenLogo'
import { COLORS, FONTS } from '../theme'

export type CoverKind = 'title' | 'devices' | 'both'

const WINDOW_SHADOW = `0 0 0 1.5px ${COLORS.paperBorder}, 0 36px 80px rgba(34, 30, 27, 0.2), 0 6px 18px rgba(34, 30, 27, 0.1)`
const PHONE_SHADOW = '0 36px 80px rgba(25, 23, 21, 0.32), 0 8px 20px rgba(25, 23, 21, 0.16)'

/** The still picture the site shows before the video plays; its middle is left for the play button. */
export const Cover: React.FC<{ readonly kind: CoverKind }> = ({ kind }) => (
  <AbsoluteFill style={{ fontFamily: FONTS.sans }}>
    <Backdrop />
    {kind === 'title' && <Name top={190} logo={150} size={150} />}
    {kind === 'title' && (
      <div style={{ position: 'absolute', top: 770, width: '100%', textAlign: 'center', fontSize: 50, fontWeight: 500, letterSpacing: '-0.015em', color: COLORS.inkSoft }}>
        Your vaults and your agent, on every device.
      </div>
    )}
    {kind === 'both' && <Name top={64} logo={96} size={96} />}
    {kind === 'devices' && <Devices left={150} top={103} width={1394} phone={424} />}
    {kind === 'both' && <Devices left={270} top={222} width={1204} phone={366} />}
  </AbsoluteFill>
)

const Name: React.FC<{ readonly top: number; readonly logo: number; readonly size: number }> = ({ top, logo, size }) => (
  <div style={{ position: 'absolute', top, width: '100%', display: 'flex', alignItems: 'center', justifyContent: 'center', gap: size * 0.3 }}>
    <NumenLogo size={logo} ringProgress={0} />
    <div style={{ fontSize: size, fontWeight: 700, letterSpacing: '-0.035em', lineHeight: 1, color: COLORS.ink }}>
      Numen <span style={{ color: COLORS.terracotta }}>Pro</span>
    </div>
  </div>
)

interface DevicesProps {
  readonly left: number
  readonly top: number
  readonly width: number
  readonly phone: number
}

/** The window with an answer of the agent, and the phone in front of its right edge. */
const Devices: React.FC<DevicesProps> = ({ left, top, width, phone }) => {
  const { part, answer } = shots.window
  const scale = width / 1180
  const bezel = phone * 0.032
  return (
    <>
      <div style={{ position: 'absolute', left, top, width, borderRadius: 18, overflow: 'hidden', boxShadow: WINDOW_SHADOW }}>
        <Img src={staticFile('screens/agent/window.webp')} style={{ width: '100%', display: 'block' }} />
        <Img
          src={staticFile(`screens/agent/answer-${String(answer - 1).padStart(2, '0')}.webp`)}
          style={{ position: 'absolute', left: part.x * scale, top: part.y * scale, width: part.width * scale, height: part.height * scale }}
        />
      </div>
      <div
        style={{ position: 'absolute', left: left + width - phone * 0.42, bottom: 1080 - top - width * 0.6271 - 46, width: phone, boxSizing: 'border-box', padding: bezel, borderRadius: phone * 0.13, backgroundColor: COLORS.darkSquircle, boxShadow: PHONE_SHADOW }}
      >
        <Img
          src={staticFile(`screens/agent/added-${String(shots.phone.added - 1).padStart(2, '0')}.webp`)}
          style={{ width: '100%', display: 'block', borderRadius: phone * 0.1 }}
        />
      </div>
    </>
  )
}
