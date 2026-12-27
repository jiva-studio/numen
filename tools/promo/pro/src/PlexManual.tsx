import React from 'react'
import { AbsoluteFill, Audio, Composition, Easing, Series, Sequence, interpolate, registerRoot, staticFile, useCurrentFrame } from 'remotion'
import { Backdrop } from './components/Backdrop'
import { HookScene } from './home/HookScene'
import { Narration } from './home/Narration'
import { Pointer } from './home/Pointer'
import { Title } from './home/Title'
import { PLEX_PLACE, WindowScene } from './home/WindowScene'
import { FPS, HEIGHT, WIDTH } from './theme'
import { ShowAgent, PlayAgentVoice, agentFrames } from './PlexAgent'
import syncTrack from './home/plex-jump.json'
import leadTrack from './home/plex-route-lead.json'
import routeTrack from './home/plex-route-take.json'
import childTrack from './home/plex-manual-child.json'
import openTrack from './home/plex-manual-open.json'

const HOOK_FRAMES = 230
const syncFrames = 380
const leadFrames = 180
const routeFrames = 1080
const childFrames = 307
const openFrames = 368
const outroFrames = 245
const routeStart = HOOK_FRAMES + syncFrames + leadFrames
const childStart = routeStart + routeFrames
const openStart = childStart + childFrames
const labelStart = openStart + openFrames
const outroStart = labelStart + agentFrames
const total = outroStart + outroFrames

const path = [
  [230,1510,1070], [278,1510,1070], [312,720,942], [337,720,942],
  [391,720,942], [432,2310,430], [450,2310,430], [464,2390,540], [515,2390,540],
  [541,2190,555], [580,575,600], [593,570,600], [622,1110,1016], [645,1110,1016],
  [698,1110,1016], [729,1570,1188], [766,1570,1188], [827,1360,922],
  [865,1114,1066], [913,1114,1066], [992,1114,1066], [1034,526,140],
  [1101,526,140], [1147,1114,546], [1196,1114,546], [1286,1114,546], [1337,526,140],
  [1407,526,140], [1450,678,804], [1510,678,804], [1587,678,804], [1634,526,140],
  [1713,526,140], [1779,1114,806], [1813,1114,806], [1855,1292,804],
  [1870,1292,804], [1898,1292,804], [1936,1200,1204], [1945,1200,1204],
  [1966,1445,1240], [2050,1445,1240], [2084,1390,1130], [2145,1390,1130],
  [2195,1254,1066], [2250,1254,1066], [2300,1110,806], [2323,1276,804],
  [2346,1276,804], [2388,1352,430], [2404,1352,430], [2433,1620,445],
  [2480,1620,445], [2530,1352,430], [2552,1352,430], [2596,1084,712],
  [2634,1084,712], [2656,984,530], [2678,984,530], [2706,826,530],
  [2725,826,530], [2751,1290,622], [2773,1290,622], [2810,1680,1092], [2850,1680,1092],
]
const clicks = [322,442,645,876,1044,1158,1346,1459,1643,1898,2201,2346,2604,2660,2719,2765]

function ShowPointer() {
  const frame = useCurrentFrame()
  const points = path.map(([at]) => at)
  const options = {
    extrapolateLeft: 'clamp', extrapolateRight: 'clamp',
    easing: Easing.bezier(.35, 0, .35, 1),
  } as const
  const x = interpolate(frame, points, path.map((point) => point[1]), options)
  const y = interpolate(frame, points, path.map((point) => point[2]), options)
  const last = clicks.filter((at) => at <= frame + 5).at(-1)
  const opacity = interpolate(frame, [245, 258, labelStart-6, labelStart], [0,1,1,0], {
    extrapolateLeft: 'clamp', extrapolateRight: 'clamp',
  })
  return <Pointer x={PLEX_PLACE.x + x * PLEX_PLACE.width / 2560} y={PLEX_PLACE.y + y * PLEX_PLACE.height / 1440}
    opacity={opacity} sinceClick={last === undefined ? -100 : frame - last} />
}

function ShowSync() {
  const frame = useCurrentFrame()
  const headline = frame < 217 ? 'Explore related ideas.'
    : frame < 332 ? 'Add a link in your note.'
    : 'See it appear in Plex.'
  return <WindowScene spec={{
    place: PLEX_PLACE, video: 'plex-jump', label: 'Plex', headline, track: syncTrack, frames: syncFrames,
    times: [
      [0, 360], [50, 814], [92, 1547], [173, 3157], [212, 3870],
      [245, 5770], [309, 7380], [328, 7870], [346, 8890], [378, 9634], [380, 9660],
    ],
    hasNext: true, isPointerExternal: true,
  }} />
}

function ShowLead() {
  const frame = useCurrentFrame()
  return <WindowScene spec={{
    place: PLEX_PLACE, video: 'plex-route-lead', label: 'Plex', track: leadTrack, frames: leadFrames,
    headline: frame < 54 ? 'See it appear in Plex.' : 'Tag the ideas that matter.',
    times: [[0, 620], [35, 1321], [57, 1740], [90, 2541], [117, 3010], [132, 5520], [leadFrames, 6440]],
    hasPrevious: true, hasNext: true, isPointerExternal: true,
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
      [0, 230], [45, 819], [86, 1513], [215, 4215], [254, 4930],
      [300, 6070], [328, 6487], [368, 7126], [508, 9747], [556, 10516],
      [600, 11600], [628, 12105], [669, 12797], [808, 15449], [853, 16195],
      [900, 16970], [953, 17997], [995, 18508], [1030, 19031], [1050, 19277],
      [1080, 19620],
    ],
    hasPrevious: true, hasNext: true, isPointerExternal: true,
  }} />
}

function ShowChild() {
  const frame = useCurrentFrame()
  return <WindowScene spec={{
    place: PLEX_PLACE, video: 'plex-manual-child', label: 'Plex', track: childTrack, frames: childFrames,
    headline: frame < 158 ? 'Drag down to create a child note.' : 'Stay on the original note.',
    times: [[0, 1840], [28, 2277], [66, 3115], [90, 3600], [140, 4770], [164, 5390], [220, 6590], [childFrames, 8350]],
    hasPrevious: true, hasNext: true, isPointerExternal: true,
  }} />
}

function ShowOpen() {
  const frame = useCurrentFrame()
  return <WindowScene spec={{
    place: PLEX_PLACE, video: 'plex-manual-open', label: 'Plex', track: openTrack, frames: openFrames,
    headline: frame < 132 ? 'Click the new note to open it.' : 'Drag up to link it to a broader idea.',
    times: [[0, 1510], [24, 1820], [85, 3150], [125, 3990], [169, 4862], [211, 5612], [240, 6510], [272, 7320], [292, 7890], [305, 9700], [openFrames, 11270]],
    hasPrevious: true, hasNext: true, isPointerExternal: true,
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
    <Backdrop driftFrames={4655} />
    <Series>
      <Series.Sequence durationInFrames={HOOK_FRAMES}><HookScene isPlex /></Series.Sequence>
      <Series.Sequence durationInFrames={syncFrames}><ShowSync /></Series.Sequence>
      <Series.Sequence durationInFrames={leadFrames}><ShowLead /></Series.Sequence>
      <Series.Sequence durationInFrames={routeFrames}><ShowRoute /></Series.Sequence>
      <Series.Sequence durationInFrames={childFrames}><ShowChild /></Series.Sequence>
      <Series.Sequence durationInFrames={openFrames}><ShowOpen /></Series.Sequence>
      <Series.Sequence durationInFrames={agentFrames}><ShowAgent /></Series.Sequence>
      <Series.Sequence durationInFrames={outroFrames}><ShowOutro /></Series.Sequence>
    </Series>
    <ShowPointer />
    <Narration lines={voice} />
    <Sequence from={labelStart} durationInFrames={agentFrames}>
      <PlayAgentVoice />
    </Sequence>
    <Sequence from={HOOK_FRAMES + 2} durationInFrames={219}>
      <Audio src={staticFile('home/plex-nav.mp3')} />
    </Sequence>
    <Sequence from={HOOK_FRAMES + 221} durationInFrames={339}>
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
