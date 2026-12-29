import { AbsoluteFill, Audio, Composition, Freeze, Series, Sequence, interpolate, registerRoot, staticFile, useCurrentFrame } from 'remotion'
import { Backdrop } from './components/Backdrop'
import { HookScene } from './home/HookScene'
import { Narration } from './home/Narration'
import { Title } from './home/Title'
import { PLEX_PLACE, WindowScene } from './home/WindowScene'
import { getPointerPlace } from './home/Pointer'
import { FPS, HEIGHT, WIDTH } from './theme'
import { ShowAgent, PlayAgentVoice, agentFrames } from './PlexAgent'
import syncTrack from './home/plex-jump.json'
import heatTrack from './home/plex-heat.json'
import leadTrack from './home/plex-route-lead.json'
import routeTrack from './home/plex-route-take.json'
import childTrack from './home/plex-manual-child.json'
import openTrack from './home/plex-manual-open.json'

const questionFrames = 230
const answerFrames = 144
const syncFrames = answerFrames + 356
const heatFrames = 132
const leadStart = questionFrames + syncFrames + heatFrames
const leadFrames = 72
const routeFrames = 1080
const childFrames = 307
const openFrames = 368
const outroFrames = 245
const routeStart = leadStart + leadFrames
const childStart = routeStart + routeFrames
const openStart = childStart + childFrames
const labelStart = openStart + openFrames
const outroStart = labelStart + agentFrames
const total = outroStart + outroFrames

function ShowSync() {
  const frame = useCurrentFrame()
  const headline = frame < 92 ? 'Plex helps you find it.'
    : frame < 244 ? 'Pick a note you remember.'
    : frame < 361 ? 'Explore related ideas.'
    : frame < 476 ? 'Add a link in your note.'
    : 'See it appear in Plex.'
  return <WindowScene spec={{
    place: PLEX_PLACE, video: 'plex-jump', label: 'Plex', track: syncTrack, frames: syncFrames,
    times: [
      [0, 0], [92, 814], [190, 1547], [317, 3157], [356, 3870],
      [389, 5770], [453, 7380], [472, 7870], [486, 8700], [syncFrames, 9430],
    ],
    hasNext: true,
    pointerFrom: 80,
    headline,
  }} />
}

function ShowHeat() {
  const frame = useCurrentFrame()
  return <WindowScene spec={{
    place: PLEX_PLACE, video: 'plex-heat', label: 'Plex', track: heatTrack, frames: heatFrames,
    headline: frame < 78 ? 'See it appear in Plex.' : 'Tag the ideas that matter.',
    times: [
      [0, 790], [4, 859], [23, 1601], [72, 3087], [98, 4039],
      [116, 4589], [heatFrames, 5210],
    ],
    hasPrevious: true, hasNext: true,
  }} />
}

function ShowLead() {
  return <WindowScene spec={{
    place: PLEX_PLACE, video: 'plex-route-lead', label: 'Plex', track: leadTrack, frames: leadFrames,
    headline: 'Tag the ideas that matter.',
    times: [[0, 3010], [22, 5520], [leadFrames, 6440]],
    hasPrevious: true, hasNext: true,
  }} />
}

function ShowRoute() {
  const frame = useCurrentFrame()
  const headline = frame < 300 ? 'Child · Explore a more specific idea.'
    : frame < 600 ? 'Parent · See the bigger idea.'
    : frame < 900 ? 'Jump · Follow a related idea across branches.'
    : 'Back to your starting point.'
  return <WindowScene spec={{
    place: PLEX_PLACE, video: 'plex-route-take', label: 'Plex', headline, track: routeTrack, frames: routeFrames,
    times: [
      [0, 230], [45, 819], [86, 1513], [112, 1930], [118, 4630], [224, 4766], [254, 4930],
      [300, 6070], [328, 6487], [368, 7126], [394, 7540], [400, 10120], [526, 10331], [556, 10516],
      [600, 11600], [628, 12105], [669, 12797], [695, 13220], [701, 15880], [823, 16023], [853, 16195],
      [900, 16970], [953, 17997], [995, 18508], [1030, 19031], [1050, 19277],
      [1080, 19620],
    ],
    hasPrevious: true, hasNext: true,
    pointerStart: getPointerPlace(leadTrack, 6440),
  }} />
}

function ShowChild() {
  const frame = useCurrentFrame()
  return <WindowScene spec={{
    place: PLEX_PLACE, video: 'plex-manual-child', label: 'Plex', track: childTrack, frames: childFrames,
    headline: frame < 158 ? 'Drag down to create a child note.' : 'Stay on the original note.',
    times: [[0, 1840], [28, 2277], [66, 3115], [90, 3600], [140, 4770], [164, 5390], [220, 6590], [childFrames, 8350]],
    hasPrevious: true, hasNext: true,
  }} />
}

function ShowOpen() {
  const frame = useCurrentFrame()
  return <WindowScene spec={{
    place: PLEX_PLACE, video: 'plex-manual-open', label: 'Plex', track: openTrack, frames: openFrames,
    headline: frame < 132 ? 'Click the new note to open it.' : 'Drag up to link it to a broader idea.',
    times: [[0, 1510], [24, 1820], [50, 2240], [56, 3750], [125, 3990], [169, 4862], [211, 5612], [240, 6510], [272, 7320], [292, 7890], [305, 9700], [openFrames, 11270]],
    hasPrevious: true, hasNext: true,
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
  const backgroundFrame = interpolate(frame, [0, questionFrames + answerFrames, total], [0, questionFrames, total - answerFrames])
  const music = interpolate(frame, [0, 25, total-110, total-1], [0, .16, .16, 0])
  return <AbsoluteFill>
    <Freeze frame={backgroundFrame}><Backdrop driftFrames={4655} /></Freeze>
    <Series>
      <Series.Sequence durationInFrames={questionFrames}><HookScene isPlex /></Series.Sequence>
      <Series.Sequence durationInFrames={syncFrames}><ShowSync /></Series.Sequence>
      <Series.Sequence durationInFrames={heatFrames}><ShowHeat /></Series.Sequence>
      <Series.Sequence durationInFrames={leadFrames}><ShowLead /></Series.Sequence>
      <Series.Sequence durationInFrames={routeFrames}><ShowRoute /></Series.Sequence>
      <Series.Sequence durationInFrames={childFrames}><ShowChild /></Series.Sequence>
      <Series.Sequence durationInFrames={openFrames}><ShowOpen /></Series.Sequence>
      <Series.Sequence durationInFrames={agentFrames}><ShowAgent /></Series.Sequence>
      <Series.Sequence durationInFrames={outroFrames}><ShowOutro /></Series.Sequence>
    </Series>
    <Narration lines={voice} />
    <Sequence from={labelStart} durationInFrames={agentFrames}>
      <PlayAgentVoice />
    </Sequence>
    <Sequence from={questionFrames - 9} durationInFrames={346}>
      <Audio src={staticFile('agent/opening2.mp3')} />
    </Sequence>
    <Sequence from={questionFrames + answerFrames + 221} durationInFrames={339}>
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
