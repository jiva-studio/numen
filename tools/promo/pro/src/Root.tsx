import type React from 'react'
import { Composition, Still } from 'remotion'
import { NumenProPromo } from './NumenProPromo'
import { Cover, type CoverKind } from './scenes/Cover'
import { FPS, HEIGHT, TIMING, WIDTH } from './theme'

const COVERS: readonly CoverKind[] = ['title', 'devices', 'both']

export const RemotionRoot: React.FC = () => {
  return (
    <>
      <Composition
        id="NumenProPromo"
        component={NumenProPromo}
        durationInFrames={TIMING.totalFrames}
        fps={FPS}
        width={WIDTH}
        height={HEIGHT}
        defaultProps={{
          hasVoiceover: true,
          hasMusic: true,
        }}
      />
      {COVERS.map((kind) => (
        <Still key={kind} id={`Cover-${kind}`} component={Cover} width={WIDTH} height={HEIGHT} defaultProps={{ kind }} />
      ))}
    </>
  )
}
