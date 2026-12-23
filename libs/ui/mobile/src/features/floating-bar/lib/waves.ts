/** The size of the box the waves are drawn in. */
export interface WaveBox {
  readonly width: number
  readonly height: number
}

/** One bar of the waves: its left edge, its width and its height, centred in the box. */
export interface WaveBar {
  readonly x: number
  readonly width: number
  readonly height: number
}

/** The bars that have left the button, the newest first, and how far the newest has moved in steps of one bar. */
export interface WaveTrail {
  readonly levels: readonly number[]
  readonly count: number
  readonly progress: number
  readonly peak: number
}

export const EMPTY_TRAIL: WaveTrail = { levels: [], count: 0, progress: 0, peak: 0 }

/** The height of the loudest wave, in parts of the height of the box. */
export const TALLEST = 0.6

/** Measures in parts of the height of the box. */
const STEP = 1 / 8
const BAR = 1 / 16
/** The ripple a silent bar keeps, so silence still moves. */
const RIPPLE = 1 / 16
const RIPPLE_TURN = 0.55
/** How many bars leave the button in a second. */
const RATE = 11
/** The longest time one frame moves the waves by, in milliseconds. */
const LONGEST_FRAME = 100

/** Moves the trail by the time of a frame. A new bar takes the loudest level since the bar before it. */
export function advanceTrail(
  trail: WaveTrail,
  level: number,
  elapsed: number,
  box: WaveBox,
): WaveTrail {
  const peak = Math.max(trail.peak, clampLevel(level))
  const progress = trail.progress + (Math.min(elapsed, LONGEST_FRAME) / 1000) * RATE
  const added = Math.floor(progress)
  if (added === 0) return { ...trail, progress, peak }
  const capacity = getCapacity(box)
  const levels = [...Array.from({ length: added }, () => peak), ...trail.levels].slice(0, capacity)
  return { levels, count: trail.count + added, progress: progress - added, peak: 0 }
}

/** The bars of a trail: the newest at the right edge of the box, the older ones to its left. */
export function getTrailBars(trail: WaveTrail, box: WaveBox): readonly WaveBar[] {
  return trail.levels.map((level, index) =>
    getBar(box, index + trail.progress, level, trail.count - index),
  )
}

function getBar({ width, height }: WaveBox, steps: number, level: number, turn: number): WaveBar {
  const flat = BAR + (RIPPLE * (1 + Math.sin(turn * RIPPLE_TURN))) / 2
  return {
    x: width - (steps + 1) * STEP * height,
    width: BAR * height,
    height: (flat + (TALLEST - flat) * level) * height,
  }
}

function getCapacity({ width, height }: WaveBox): number {
  return height > 0 ? Math.ceil(width / (STEP * height)) + 1 : 0
}

function clampLevel(level: number): number {
  return Number.isNaN(level) ? 0 : Math.min(1, Math.max(0, level))
}
