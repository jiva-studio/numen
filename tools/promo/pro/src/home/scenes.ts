import { AudioLines, Bot, FileText, Waypoints } from 'lucide-react'
import agentTrack from './agentPointer.json'
import booksTrack from './booksPointer.json'
import lectureTrack from './lecturePointer.json'
import mapTrack from './mapPointer.json'
import notesTrack from './notesPointer.json'
import { PANELS_TOP, RECORDING, type Rect, type SceneSpec, type WindowSpec } from './PanelScene'

const NOTE = { icon: FileText, label: 'Note' }
const PLEX = { icon: Waypoints, label: 'Plex' }
const LECTURE = { icon: AudioLines, label: 'Lecture' }
const AGENT = { icon: Bot, label: 'Agent' }

/** A panel of the window from one side to the other, down to the bottom of the recording. */
const getPanel = (from: number, to: number): Rect => ({
  x: from,
  y: PANELS_TOP,
  width: to - from,
  height: RECORDING.height - PANELS_TOP,
})

export const NOTES: SceneSpec = {
  video: 'notes',
  track: notesTrack,
  label: 'Notes',
  headline: 'Write, and link as you go.',
  frames: 370,
  typing: [126, 370],
  times: [
    [0, 0],
    [90, 250],
    [118, 750],
    [330, 4600],
    [350, 4830],
  ],
  panels: [
    {
      panel: getPanel(618, RECORDING.width),
      source: { x: 628, y: 110, width: 1900, height: 800 },
      target: { x: 295, y: 352, width: 1330, height: 560 },
      tab: NOTE,
    },
  ],
}

export const MAP: SceneSpec = {
  video: 'map',
  track: mapTrack,
  label: 'Map',
  headline: 'See how your thoughts connect.',
  frames: 410,
  times: [
    [0, 0],
    [104, 520],
    [140, 1100],
    [146, 1186],
    [200, 2060],
    [272, 3214],
    [330, 4180],
    [410, 5500],
  ],
  panels: [
    {
      panel: getPanel(0, 1486),
      source: { x: 96, y: 356, width: 1300, height: 939 },
      target: { x: 104, y: 334, width: 976, height: 705 },
      tab: PLEX,
    },
    {
      panel: getPanel(1488, RECORDING.width),
      source: { x: 1496, y: 112, width: 1056, height: 620 },
      target: { x: 1140, y: 476, width: 680, height: 399 },
      tab: NOTE,
      isLiftedByClicks: true,
    },
  ],
}

export const LECTURES: SceneSpec = {
  video: 'lecture',
  track: lectureTrack,
  label: 'Lectures',
  headline: 'Turn a lecture into text.',
  frames: 390,
  typing: [205, 400],
  times: [
    [0, 0],
    [90, 350],
    [136, 1096],
    [176, 1700],
    [225, 2500],
    [385, 5167],
  ],
  panels: [
    {
      panel: getPanel(618, RECORDING.width),
      source: { x: 640, y: 110, width: 1900, height: 780 },
      target: { x: 295, y: 352, width: 1330, height: 546 },
      tab: LECTURE,
    },
  ],
}

export const BOOKS: WindowSpec = {
  video: 'books',
  track: booksTrack,
  label: 'Books',
  headline: 'Ask your books.',
  frames: 400,
  typing: [122, 180],
  times: [
    [0, 0],
    [70, 100],
    [100, 1200],
    [118, 2471],
    [178, 6300],
    [190, 6537],
    [208, 7100],
    [232, 7950],
    [252, 8900],
    [280, 9792],
    [292, 10000],
    [400, 11600],
  ],
}

export const AGENT_MAP: SceneSpec = {
  video: 'agent',
  track: agentTrack,
  label: 'Agent',
  headline: 'Let your agent build the map.',
  frames: 390,
  typing: [112, 390],
  times: [
    [0, 0],
    [84, 500],
    [106, 1022],
    [176, 5200],
    [188, 5400],
    [236, 6400],
    [262, 6950],
    [282, 7300],
    [390, 9000],
  ],
  panels: [
    {
      panel: getPanel(0, 1486),
      source: { x: 150, y: 440, width: 1180, height: 820 },
      target: { x: 140, y: 352, width: 897, height: 623 },
      tab: PLEX,
    },
    {
      panel: getPanel(1488, RECORDING.width),
      source: { x: 1500, y: 476, width: 1050, height: 960 },
      target: { x: 1088, y: 400, width: 672, height: 614 },
      tab: AGENT,
      pan: { from: 190, to: 222, y: 112 },
    },
  ],
}

export const THEMES: WindowSpec = {
  video: 'themes',
  track: { points: [[0, 0, 0]], clicks: [] },
  label: 'Themes',
  headline: 'Make it yours.',
  frames: 440,
  times: [
    [24, 0],
    [440, 6933],
  ],
  typing: [0, 440],
}
