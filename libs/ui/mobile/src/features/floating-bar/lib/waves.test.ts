import { describe, expect, it } from 'vitest'
import { EMPTY_TRAIL, TALLEST, advanceTrail, getTrailBars, type WaveTrail } from './waves'

const BOX = { width: 200, height: 40 }
const FRAME = 20

const hear = (levels: readonly number[], trail: WaveTrail = EMPTY_TRAIL): WaveTrail =>
  levels.reduce((before, level) => advanceTrail(before, level, FRAME, BOX), trail)

const hearFor = (level: number, duration: number, trail?: WaveTrail) =>
  hear(Array<number>(duration / FRAME).fill(level), trail)

const getHeights = (trail: WaveTrail) => getTrailBars(trail, BOX).map(({ height }) => height)

describe('the waves of a dictation', () => {
  it('have no bars before the first sound', () => {
    expect(getTrailBars(EMPTY_TRAIL, BOX)).toEqual([])
  })

  it('stay low in silence and grow with the loudness', () => {
    const [silent, spoken, loud] = [0, 0.5, 1].map((level) => getHeights(hearFor(level, 1000)))
    expect(Math.max(...silent!)).toBeLessThan(BOX.height / 4)
    expect(Math.min(...spoken!)).toBeGreaterThan(Math.max(...silent!))
    expect(Math.min(...loud!)).toBeGreaterThan(Math.max(...spoken!))
    expect(Math.max(...loud!)).toBeLessThanOrEqual(BOX.height)
  })

  it('tell quiet, normal and loud speech apart', () => {
    const [silent, quiet, normal, loud] = [0, 0.25, 0.5, 0.85].map((level) =>
      getHeights(hearFor(level, 1000)),
    )
    expect(Math.min(...quiet!)).toBeGreaterThan(Math.max(...silent!) * 1.3)
    expect(Math.min(...normal!)).toBeGreaterThan(Math.max(...quiet!) * 1.3)
    expect(Math.min(...loud!)).toBeGreaterThan(Math.max(...normal!) * 1.3)
  })

  it('reach the greatest height at the loudest level', () => {
    for (const height of getHeights(hearFor(1, 1000))) {
      expect(height).toBeCloseTo(TALLEST * BOX.height)
    }
  })

  it('start at the right edge and run to the left', () => {
    const [newest, next] = getTrailBars(hearFor(1, 1000), BOX)
    expect(newest!.width).toBe(2.5)
    expect(newest!.x + newest!.width).toBeLessThanOrEqual(BOX.width)
    expect(newest!.x).toBeGreaterThan(BOX.width * 0.9)
    expect(next!.x).toBeLessThan(newest!.x)
  })

  it('advance by elapsed time with a hundred millisecond limit', () => {
    expect(advanceTrail(EMPTY_TRAIL, 1, 20, BOX).count).toBe(0)
    const trail = advanceTrail(EMPTY_TRAIL, 1, 500, BOX)
    expect(trail.count).toBe(1)
    expect(trail.progress).toBeCloseTo(0.1)
    expect(advanceTrail(trail, 1, 100, BOX).count).toBe(2)
  })

  it('keep the same ripple on a silent bar as it moves left', () => {
    const first = advanceTrail(EMPTY_TRAIL, 0, 100, BOX)
    const second = advanceTrail(first, 0, 100, BOX)
    const height = getHeights(first)[0]!
    expect(height).toBeCloseTo(4.403, 2)
    expect(getHeights(second)[1]).toBe(height)
  })

  it('leave no bars in a box with no height', () => {
    expect(advanceTrail(EMPTY_TRAIL, 1, 100, { width: 200, height: 0 }).levels).toEqual([])
  })

  it('keep the height a bar was made with after the voice goes quiet', () => {
    const heights = getHeights(hearFor(0, 500, hearFor(1, 500)))
    expect(heights.at(-1)!).toBeGreaterThan(heights[0]! * 2)
  })

  it('keep a sound shorter than one bar', () => {
    const heights = getHeights(hear([1, ...Array<number>(10).fill(0)]))
    expect(Math.max(...heights)).toBeGreaterThan(BOX.height / 2)
  })

  it('hold no more bars than the row has room for', () => {
    const minute = getTrailBars(hearFor(1, 60_000), BOX)
    expect(minute.length).toBe(getTrailBars(hearFor(1, 120_000), BOX).length)
    expect(minute.at(-1)!.x).toBeLessThanOrEqual(0)
  })

  it.each([
    ['above 1', 7, 1],
    ['below 0', -3, 0],
    ['not a number', Number.NaN, 0],
  ])('draw a level %s as the nearest level there is', (_name, level, nearest) => {
    expect(getHeights(hearFor(level, 1000))).toEqual(getHeights(hearFor(nearest, 1000)))
  })
})
