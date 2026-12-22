import type React from 'react'
import { Img, staticFile } from 'remotion'
import { COLORS } from '../theme'

const SHADOW = '0 28px 60px rgba(25, 23, 21, 0.20), 0 6px 16px rgba(25, 23, 21, 0.10)'

interface MiniWindowProps {
  readonly width: number
  /** The picture of the window, under public. */
  readonly screen: string
}

/** The whole window of the app. */
export const MiniWindow: React.FC<MiniWindowProps> = ({ width, screen }) => (
  <Img
    src={staticFile(screen)}
    style={{
      width,
      display: 'block',
      borderRadius: 14,
      boxShadow: `0 0 0 1.5px ${COLORS.paperBorder}, ${SHADOW}`,
    }}
  />
)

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
      boxShadow: SHADOW,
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
