/** What the wave draws: the outline of the filled part, the height of its crests, and whether it takes the warning colour. */
export interface WaveView {
  readonly path: string
  readonly top: number
  readonly isHigh: boolean
}

/** The box the outline is drawn in: two lengths of the wave side by side, so moving by one of them repeats it. */
export const WAVE_BOX = '0 0 200 100'

const HIGH_PERCENT = 75
/** The height of a crest over the level, in percent of the box. */
const CREST = 4.5
/** Closer than this to the bottom or the top the crests get lower, so an empty box is empty and a full one is full. */
const FLAT_PERCENT = 12

/** The wave of a percent from 0 to 100; one outside of it is drawn as the nearest end, an invalid one as empty. */
export function getWaveView(percent: number): WaveView {
  const level = Number.isNaN(percent) ? 0 : Math.min(100, Math.max(0, percent))
  const crest = CREST * Math.min(1, level / FLAT_PERCENT, (100 - level) / FLAT_PERCENT)
  return {
    path: `M0 ${100 - level}q25 ${-2 * crest} 50 0t50 0t50 0t50 0V100H0Z`,
    top: level + crest,
    isHigh: level >= HIGH_PERCENT,
  }
}
