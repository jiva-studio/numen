import type React from 'react'
import { Img, staticFile } from 'remotion'
import { COLORS } from '../theme'

const SHADOW = '0 28px 60px rgba(25, 23, 21, 0.20), 0 6px 16px rgba(25, 23, 21, 0.10)'

interface MiniLaptopProps {
  readonly width: number
  /** The picture on its screen, under public. */
  readonly screen: string
}

/** A laptop with the whole window on its screen. */
export const MiniLaptop: React.FC<MiniLaptopProps> = ({ width, screen }) => {
  const lid = width * 0.9
  return (
    <div style={{ width, display: 'flex', flexDirection: 'column', alignItems: 'center' }}>
      <div
        style={{
          width: lid,
          boxSizing: 'border-box',
          padding: '9px 9px 11px',
          borderRadius: '16px 16px 0 0',
          backgroundColor: COLORS.darkSquircle,
          boxShadow: SHADOW,
        }}
      >
        <Img src={staticFile(screen)} style={{ width: '100%', display: 'block', borderRadius: 7 }} />
      </div>
      <div
        style={{
          position: 'relative',
          width,
          height: 15,
          borderRadius: '3px 3px 14px 14px',
          background: 'linear-gradient(#E9E4DA, #BDB5A8)',
          boxShadow: '0 14px 26px rgba(25, 23, 21, 0.16)',
        }}
      >
        <div
          style={{
            position: 'absolute',
            left: '50%',
            width: 76,
            height: 6,
            marginLeft: -38,
            borderRadius: '0 0 8px 8px',
            backgroundColor: '#A79F92',
          }}
        />
      </div>
    </div>
  )
}

interface MiniPhoneProps {
  readonly width: number
  /** The pictures on its screen before and after the note arrives, under public. */
  readonly before: string
  readonly after: string
  /** How far the note has arrived, from 0 to 1. */
  readonly arrived: number
}

/** A phone whose screen turns to the note as it arrives. */
export const MiniPhone: React.FC<MiniPhoneProps> = ({ width, before, after, arrived }) => (
  <div
    style={{
      width,
      boxSizing: 'border-box',
      padding: 8,
      borderRadius: 36,
      backgroundColor: COLORS.darkSquircle,
      boxShadow: `0 0 0 ${arrived * 4}px rgba(46, 125, 79, 0.55), ${SHADOW}`,
    }}
  >
    <div style={{ position: 'relative', aspectRatio: '1 / 2', borderRadius: 28, overflow: 'hidden' }}>
      <Img
        src={staticFile(before)}
        style={{ position: 'absolute', bottom: 0, width: '100%', display: 'block' }}
      />
      <Img
        src={staticFile(after)}
        style={{ position: 'absolute', inset: 0, width: '100%', opacity: arrived }}
      />
      <div
        style={{
          position: 'absolute',
          top: 9,
          left: '50%',
          width: 62,
          height: 15,
          marginLeft: -31,
          borderRadius: 99,
          backgroundColor: COLORS.darkSquircle,
        }}
      />
    </div>
  </div>
)
