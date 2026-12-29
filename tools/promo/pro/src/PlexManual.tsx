import { AbsoluteFill, Audio, Composition, Series, Sequence, interpolate, registerRoot, staticFile, useCurrentFrame } from 'remotion'
import { Backdrop } from './components/Backdrop'
import { HookScene } from './home/HookScene'
import { Narration } from './home/Narration'
import { Title } from './home/Title'
import { PLEX_PLACE, WindowScene } from './home/WindowScene'
import { FPS, HEIGHT, WIDTH } from './theme'
import { PlayAgentVoice, agentFrames } from './PlexAgent'
import track from './home/plex-continuous.json'
import timing from './home/plex-retimed-timing.json'

const questionFrames = 230
const routeStart = 934
const childStart = routeStart + 1080
const labelStart = childStart + 675
const outroStart = labelStart + agentFrames
const total = outroStart + 245

function ShowPlex() {
  const frame = useCurrentFrame()
  const position = questionFrames + frame
  const agent = position - labelStart
  const headline = frame < 92 ? 'Plex helps you find it.'
    : frame < 244 ? 'Pick a note you remember.'
    : frame < 361 ? 'Explore related ideas.'
    : frame < 476 ? 'Add a link in your note.'
    : frame < 578 ? 'See it appear in Plex.'
    : position < routeStart ? 'Tag the ideas that matter.'
    : position < routeStart + 300 ? 'Child · Explore a more specific idea.'
    : position < routeStart + 600 ? 'Parent · See the bigger idea.'
    : position < routeStart + 900 ? 'Jump · Follow a related idea across branches.'
    : position < childStart ? 'Back to your starting point.'
    : position < childStart + 158 ? 'Drag down to create a child note.'
    : position < childStart + 307 ? 'Stay on the original note.'
    : position < childStart + 439 ? 'Click the new note to open it.'
    : position < labelStart ? 'Drag up to link it to a broader idea.'
    : agent < 305 ? 'Say what the connection means.'
    : agent < timing.first ? 'Let your agent build the map.'
    : agent < timing.children ? 'Ask for two connected notes.'
    : agent < timing.second ? 'Two child notes, linked by a jump.'
    : agent < timing.parent ? 'Ask for a broader topic.'
    : 'A parent above. A jump across branches.'

  return <WindowScene spec={{
    place: PLEX_PLACE, video: 'plex-continuous', label: 'Plex', headline, track,
    frames: outroStart - questionFrames,
    times: timing.times.map(([at, time]) => [at, time] as const),
    hidePointer: timing.typing.map(([from, to]) => [from, to] as const),
    pointerFrom: 80,
  }} />
}

function ShowOutro() {
  return <Title frame={useCurrentFrame()-8} line="Turn information into knowledge." address="numen.md" />
}

const voice = [
  {at: 6, from: 0, to: 3.56},
  {at: labelStart + 26, from: 13.42, to: 17.25},
  {at: outroStart + 6, from: 17.25, to: 20.4},
]

function PlexManual() {
  const frame = useCurrentFrame()
  const music = interpolate(frame, [0, 25, total-110, total-1], [0, .16, .16, 0])
  return <AbsoluteFill>
    <Backdrop />
    <Series>
      <Series.Sequence durationInFrames={questionFrames}><HookScene isPlex /></Series.Sequence>
      <Series.Sequence durationInFrames={outroStart - questionFrames}><ShowPlex /></Series.Sequence>
      <Series.Sequence durationInFrames={total - outroStart}><ShowOutro /></Series.Sequence>
    </Series>
    <Narration lines={voice} />
    <Sequence from={labelStart} durationInFrames={agentFrames}>
      <PlayAgentVoice />
    </Sequence>
    <Sequence from={questionFrames - 9} durationInFrames={346}>
      <Audio src={staticFile('agent/opening2.mp3')} />
    </Sequence>
    <Sequence from={questionFrames + 365} durationInFrames={339}>
      <Audio src={staticFile('home/plex-wide.mp3')} startFrom={206} />
    </Sequence>
    <Sequence from={routeStart + 5} durationInFrames={1052}>
      <Audio src={staticFile('home/plex-general.mp3')} />
    </Sequence>
    <Sequence from={childStart + 1} durationInFrames={654}>
      <Audio src={staticFile('home/plex-create.mp3')} />
    </Sequence>
    <Audio src={staticFile('audio/music.mp3')} volume={music} />
  </AbsoluteFill>
}
registerRoot(() => <Composition id="PlexManual" component={PlexManual} durationInFrames={total} fps={FPS} width={WIDTH} height={HEIGHT} />)
