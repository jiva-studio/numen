import type React from 'react'
import { Audio, Sequence, staticFile } from 'remotion'
import { FPS } from '../theme'

export interface Line {
  readonly at: number
  readonly from: number
  readonly to: number
}

/** The lines of a scene, cut from the one recording of the voice. */
export const Narration: React.FC<{ readonly lines: readonly Line[] }> = ({ lines }) => (
  <>
    {lines.map(({ at, from, to }) => (
      <Sequence key={from} from={at} durationInFrames={Math.round((to - from) * FPS)}>
        <Audio
          src={staticFile('home/voice.mp3')}
          startFrom={Math.round(from * FPS)}
          endAt={Math.round(to * FPS)}
        />
      </Sequence>
    ))}
  </>
)
