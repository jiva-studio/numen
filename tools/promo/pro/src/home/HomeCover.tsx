import type React from 'react'
import { AbsoluteFill, Img, staticFile } from 'remotion'
import { Backdrop } from '../components/Backdrop'
import { Name, WINDOW_SHADOW } from '../scenes/Cover'
import { FONTS } from '../theme'

const WINDOW = { width: 1400, height: 774 }

/** The still picture the home page shows before the video plays; the play button lies over its middle. */
interface HomeCoverProps {
  readonly windowImage?: string
  readonly plan?: string
}

export const HomeCover: React.FC<HomeCoverProps> = ({ windowImage = 'home/window.webp', plan }) => (
  <AbsoluteFill style={{ fontFamily: FONTS.sans }}>
    <Backdrop />
    <Name top={64} size={96} plan={plan} />
    <div
      style={{
        position: 'absolute',
        left: (1920 - WINDOW.width) / 2,
        top: 222,
        ...WINDOW,
        borderRadius: 18,
        overflow: 'hidden',
        boxShadow: WINDOW_SHADOW,
      }}
    >
      {/* The picture has a frame of its own, two of its pixels wide, which stays outside. */}
      <Img
        src={staticFile(windowImage)}
        style={{ position: 'absolute', left: -1, top: -1, width: WINDOW.width + 2 }}
      />
    </div>
  </AbsoluteFill>
)
