import { describe, expect, it } from 'vitest'
import { getWaveView } from './waveView'

describe('getWaveView', () => {
  it('draws the surface at the level of the percent', () => {
    expect(getWaveView(50).path).toBe('M0 50q25 -9 50 0t50 0t50 0t50 0V100H0Z')
  })

  it('draws a flat surface at the bottom and at the top', () => {
    expect(getWaveView(0).path).toMatch(/^M0 100q25 -?0 50 0/)
    expect(getWaveView(100).path).toMatch(/^M0 0q25 -?0 50 0/)
  })

  it('returns the height of the crests, and none of an empty box', () => {
    expect(getWaveView(50).top).toBe(54.5)
    expect(getWaveView(0).top).toBe(0)
    expect(getWaveView(6).top).toBe(8.25)
    expect(getWaveView(94).top).toBe(96.25)
  })

  it('takes the warning colour from 75 percent', () => {
    expect(getWaveView(74).isHigh).toBe(false)
    expect(getWaveView(75).isHigh).toBe(true)
  })

  it('draws a percent out of range as the nearest end and an invalid one as empty', () => {
    expect(getWaveView(140)).toEqual(getWaveView(100))
    expect(getWaveView(-1)).toEqual(getWaveView(0))
    expect(getWaveView(Number.NaN)).toEqual(getWaveView(0))
  })
})
