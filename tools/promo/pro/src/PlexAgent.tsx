import { useCurrentFrame, Audio, Sequence, staticFile } from 'remotion'
import { PLEX_PLACE, WindowScene } from './home/WindowScene'
import { FPS } from './theme'
import track from './home/plex-continuous.json'
import timing from './home/plex-retimed-timing.json'

const closingFrames = 6 * FPS
export const agentFrames = timing.frames + closingFrames

export function ShowAgent() {
  const frame = useCurrentFrame()
  const headline = frame < 305 ? 'Say what the connection means.'
    : frame < timing.first ? 'Let your agent build the map.'
    : frame < timing.children ? 'Ask for two connected notes.'
    : frame < timing.second ? 'Two child notes, linked by a jump.'
    : frame < timing.parent ? 'Ask for a broader topic.'
    : 'A parent above. A jump across branches.'
  return <WindowScene spec={{
    place: PLEX_PLACE, video: 'plex-retimed', label: 'Plex', headline, track, frames: agentFrames,
    times: timing.times.map(([at, time]) => [at, time] as const),
    hasPrevious: true, hidePointer: timing.typing.map(([from, to]) => [from, to] as const),
  }} />
}

export function PlayAgentVoice() {
  return <>
    {timing.voice.map(({ at, from, to }) => (
      <Sequence key={from} from={at} durationInFrames={to - from}>
        <Audio src={staticFile('agent/voice.mp3')} startFrom={from} endAt={to} />
      </Sequence>
    ))}
    <Sequence from={timing.frames} durationInFrames={closingFrames}>
      <Audio src={staticFile('agent/closing2.mp3')} />
    </Sequence>
  </>
}
