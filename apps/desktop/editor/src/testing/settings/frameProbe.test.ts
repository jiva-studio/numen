import { describe, expect, it } from 'vitest'
import { findDiscontinuities } from './frameProbe'

const frame = (n: number, at: number, top: number, fades: string[] = []) => ({
  n,
  at,
  top,
  height: 28,
  classes: new Set<string>(),
  fades: new Set(fades),
  isSameNode: true,
})

const move = (gap: number, fades?: string[]) =>
  new Map([['row', [frame(0, 0, 0), frame(1, gap, 28, fades)]]])

describe('the discontinuities of a frame probe', () => {
  it('report a row that moves a place in one normal frame', () => {
    expect(findDiscontinuities(move(16, ['transform']))).toHaveLength(1)
  })

  it('accept a row that moves a place in one slow frame while it shifts', () => {
    expect(findDiscontinuities(move(50, ['transform']))).toStrictEqual([])
  })

  it('report a row that moves a place in one slow frame without shifting', () => {
    expect(findDiscontinuities(move(50))).toHaveLength(1)
  })

  it('report a row that moves further than its height in one slow frame', () => {
    const frames = new Map([['row', [frame(0, 0, 0), frame(1, 50, 40, ['transform'])]]])

    expect(findDiscontinuities(frames)).toHaveLength(1)
  })
})
