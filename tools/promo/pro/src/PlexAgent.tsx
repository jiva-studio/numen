import { Audio, Sequence, staticFile } from 'remotion'
import { FPS } from './theme'
import timing from './home/plex-retimed-timing.json'

const closingFrames = 6 * FPS
export const agentFrames = timing.frames + closingFrames

const voiceRate = 0.9

export function PlayAgentVoice() {
  return <>
    {timing.voice.map(({ at, from, to }) => (
      <Sequence key={from} from={at} durationInFrames={Math.ceil((to - from) / voiceRate)}>
        <Audio src={staticFile('agent/voice.mp3')} startFrom={from} endAt={to} playbackRate={voiceRate} />
      </Sequence>
    ))}
    <Sequence from={timing.frames} durationInFrames={closingFrames}>
      <Audio src={staticFile('agent/closing2.mp3')} />
    </Sequence>
  </>
}
