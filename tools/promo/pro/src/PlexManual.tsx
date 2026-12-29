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
const agentStart = questionFrames + actions.agent + 10
const outroStart = agentStart + agentFrames
const total = outroStart + 245

function ShowPlex() {
  const frame = useCurrentFrame()
  const agent = questionFrames + frame - agentStart
  const headline = frame < actions.pick ? 'Plex helps you find it.'
    : frame < actions.link ? 'Pick a note you remember.'
    : frame < actions.appear ? 'Add a link in your note.'
    : frame < actions.source ? 'See it appear in Plex.'
    : frame < actions.tag ? 'You found the source.'
    : frame < actions.openChild ? 'Tag the ideas that matter.'
    : frame < actions.parent ? 'Child · Explore a more specific idea.'
    : frame < actions.followJump ? 'Parent · See the bigger idea.'
    : frame < actions.back ? 'Jump · Follow a related idea across branches.'
    : frame < actions.drag ? 'Back to your starting point.'
    : frame < actions.stay ? 'Drag down to create a child note.'
    : frame < actions.open ? 'Stay on the original note.'
    : frame < actions.up ? 'Click the new note to open it.'
    : frame < actions.connection ? 'Drag up to link it to a broader idea.'
    : frame < actions.agent ? 'Say what the connection means.'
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

const lines = [
  { at: actions.link, file: 'home/plex-wide', from: 214, to: 308 },
  { at: actions.appear, file: 'home/plex-wide', from: 319, to: 411 },
  { at: actions.source, file: 'agent/voice', from: 0, to: 90 },
  { at: actions.tag, file: 'home/plex-wide', from: 428, to: 535 },
  { at: actions.openChild, file: 'home/plex-general', from: 0, to: 274, rate: 1.07 },
  { at: actions.parent, file: 'home/plex-general', from: 291, to: 598, rate: 1.07 },
  { at: actions.followJump, file: 'home/plex-general', from: 614, to: 864, rate: 1.07 },
  { at: actions.back, file: 'home/plex-general', from: 874, to: 1047, rate: 1.07 },
  { at: actions.drag, file: 'home/plex-create', from: 0, to: 147 },
  { at: actions.stay, file: 'home/plex-create', from: 166, to: 286 },
  { at: actions.open, file: 'home/plex-create', from: 315, to: 425 },
  { at: actions.up, file: 'home/plex-create', from: 439, to: 650, rate: 0.89 },
  { at: actions.connection - 15, file: 'home/voice', from: 805, to: 1035, rate: 0.89 },
]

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
    <Sequence from={questionFrames - 9} durationInFrames={346}>
      <Audio src={staticFile('agent/opening2.mp3')} />
    </Sequence>
    {lines.map(({ at, file, from, to, rate = 1 }) => (
      <Sequence key={at} from={questionFrames + at} durationInFrames={Math.ceil((to - from) / rate)}>
        <Audio src={staticFile(`${file}.mp3`)} startFrom={from} endAt={to} playbackRate={rate} />
      </Sequence>
    ))}
    <Audio src={staticFile('audio/music.mp3')} volume={music} />
  </AbsoluteFill>
}
registerRoot(() => <Composition id="PlexManual" component={PlexManual} durationInFrames={total} fps={FPS} width={WIDTH} height={HEIGHT} />)
