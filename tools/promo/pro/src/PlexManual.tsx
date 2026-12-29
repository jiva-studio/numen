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
const { actions } = timing
const agentStart = questionFrames + timing.times[1][0] - timing.first
const outroStart = agentStart + agentFrames
const total = outroStart + 245

function ShowPlex() {
  const frame = useCurrentFrame()
  const agent = questionFrames + frame - agentStart
  const headline = frame < actions.demon ? 'Plex helps you find it.'
    : frame < actions.edit ? 'Pick a note you remember.'
    : frame < actions.graph ? 'Add a link in your note.'
    : frame < actions.leave ? 'See it appear in Plex.'
    : frame < actions.child ? 'Tag the ideas that matter.'
    : frame < actions.parentNote ? 'Child · Explore a more specific idea.'
    : frame < actions.jump ? 'Parent · See the bigger idea.'
    : frame < actions.jumpBack ? 'Jump · Follow a related idea across branches.'
    : frame < actions.create ? 'Back to your starting point.'
    : frame < actions.created ? 'Drag down to create a child note.'
    : frame < actions.select ? 'Stay on the original note.'
    : frame < actions.higher ? 'Click the new note to open it.'
    : frame < actions.label ? 'Drag up to link it to a broader idea.'
    : frame < actions.labeled ? 'Say what the connection means.'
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
    pointerFrom: 32,
  }} />
}

function ShowOutro() {
  return <Title frame={useCurrentFrame()-8} line="Turn information into knowledge." address="numen.md" />
}

const voice = [
  {at: 6, from: 0, to: 3.56},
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
    <Sequence from={agentStart} durationInFrames={agentFrames}>
      <PlayAgentVoice />
    </Sequence>
    <Sequence from={questionFrames - 9} durationInFrames={368}>
      <Audio src={staticFile('agent/opening2.mp3')} playbackRate={0.96} />
    </Sequence>
    <Sequence from={613} durationInFrames={228}>
      <Audio src={staticFile('home/plex-wide.mp3')} startFrom={206} endAt={421} playbackRate={0.94} />
    </Sequence>
    <Sequence from={898} durationInFrames={111}>
      <Audio src={staticFile('home/plex-wide.mp3')} startFrom={421} playbackRate={0.97} />
    </Sequence>
    <Sequence from={1033} durationInFrames={1052}>
      <Audio src={staticFile('home/plex-general.mp3')} />
    </Sequence>
    <Sequence from={2101} durationInFrames={718}>
      <Audio src={staticFile('home/plex-create.mp3')} playbackRate={0.91} />
    </Sequence>
    <Sequence from={questionFrames + actions.label + 6} durationInFrames={253}>
      <Audio src={staticFile('home/voice.mp3')} startFrom={805} endAt={1035} playbackRate={0.91} />
    </Sequence>
    <Audio src={staticFile('audio/music.mp3')} volume={music} />
  </AbsoluteFill>
}
registerRoot(() => <Composition id="PlexManual" component={PlexManual} durationInFrames={total} fps={FPS} width={WIDTH} height={HEIGHT} />)
