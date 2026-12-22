import type React from 'react'
import { Img, spring, staticFile, useCurrentFrame, useVideoConfig } from 'remotion'
import { COLORS } from '../theme'

/** The size of each screen in the pixels of the app; a mark is placed in them. */
const DEVICES = {
  window: { width: 1180, height: 740, radius: 14, bezel: 0 },
  phone: { width: 390, height: 844, radius: 46, bezel: 9 },
} as const

export interface Box {
  readonly x: number
  readonly y: number
  readonly width: number
  readonly height: number
}

interface ScreenProps {
  /** The picture under public/screens, without `-light.webp`. */
  readonly name: string
  readonly device: keyof typeof DEVICES
  readonly width: number
  readonly delay?: number
  /** A line of the screen drawn over with a marker. */
  readonly mark?: Box
  readonly markDelay?: number
}

/** The height a screen takes at `width`, its bezel included. */
export const getScreenHeight = (device: keyof typeof DEVICES, width: number): number => {
  const { bezel, ...size } = DEVICES[device]
  return ((width - 2 * bezel) * size.height) / size.width + 2 * bezel
}

/** One whole screen of the app, never cropped. */
export const Screen: React.FC<ScreenProps> = ({
  name,
  device,
  width,
  delay = 0,
  mark,
  markDelay = 40,
}) => {
  const frame = useCurrentFrame()
  const { fps } = useVideoConfig()
  const { bezel, radius, ...size } = DEVICES[device]
  const enter = spring({ frame: frame - delay, fps, config: { damping: 20, stiffness: 110 } })
  const drawn = spring({ frame: frame - delay - markDelay, fps, config: { damping: 24 } })
  const scale = (width - 2 * bezel) / size.width

  return (
    <div
      style={{
        flex: 'none',
        width,
        height: getScreenHeight(device, width),
        boxSizing: 'border-box',
        padding: bezel,
        borderRadius: radius,
        background: COLORS.ink,
        boxShadow: '0 0 0 1px rgba(34, 30, 27, 0.14), 0 30px 70px rgba(34, 30, 27, 0.20)',
        opacity: enter,
        transform: `translateY(${(1 - enter) * 40}px)`,
      }}
    >
      <div
        style={{
          position: 'relative',
          height: '100%',
          borderRadius: radius - bezel,
          overflow: 'hidden',
        }}
      >
        <Img
          src={staticFile(`screens/${name}-light.webp`)}
          style={{ display: 'block', width: '100%', height: '100%' }}
        />
        {mark && (
          <div
            style={{
              position: 'absolute',
              left: mark.x * scale,
              top: mark.y * scale,
              width: mark.width * scale * drawn,
              height: mark.height * scale,
              borderRadius: 6 * scale,
              background: COLORS.marker,
              mixBlendMode: 'multiply',
            }}
          />
        )}
      </div>
    </div>
  )
}
