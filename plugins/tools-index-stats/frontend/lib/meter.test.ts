import { describe, expect, it } from 'vitest'
import { EMPTY_METER, observe, type MeterCounts, type MeterReading, type MeterState } from './meter'

const START = Date.UTC(2026, 10, 2, 12)

const createMeter = () => {
  let state: MeterState = EMPTY_METER
  return (afterMs: number, counts: MeterCounts): MeterReading => {
    const observed = observe(state, START + afterMs, counts)
    state = observed.state
    return observed.reading
  }
}

describe('the meter', () => {
  it('measures the rise of the vectors over the window while chunks wait', () => {
    const read = createMeter()

    expect(read(0, { vectors: 100, chunks: 1000, sources: 4 })).toStrictEqual({})
    expect(read(500, { vectors: 110, chunks: 1000, sources: 4 })).toStrictEqual({
      changedAt: START + 500,
    })
    expect(read(1_000, { vectors: 120, chunks: 1000, sources: 4 }).speed).toBe(20)
    expect(read(2_000, { vectors: 140, chunks: 1000, sources: 4 }).speed).toBe(20)
  })

  it('forgets the observations older than the window', () => {
    const read = createMeter()
    read(0, { vectors: 0, chunks: 1000, sources: 1 })
    read(9_000, { vectors: 900, chunks: 1000, sources: 1 })

    expect(read(10_000, { vectors: 900, chunks: 1000, sources: 1 }).speed).toBe(90)
    expect(read(11_000, { vectors: 920, chunks: 1000, sources: 1 }).speed).toBe(10)
  })

  it('has no speed once the index is embedded, and a speed of zero when the count falls', () => {
    const read = createMeter()
    read(0, { vectors: 500, chunks: 1000, sources: 1 })

    expect(read(2_000, { vectors: 400, chunks: 900, sources: 1 }).speed).toBe(0)
    expect(read(4_000, { vectors: 900, chunks: 900, sources: 1 }).speed).toBeUndefined()
    expect(read(5_000, { vectors: 900, chunks: 1000, sources: 1 }).speed).toBeUndefined()
  })

  it('keeps the time of the observation that last differed', () => {
    const read = createMeter()

    expect(read(0, { vectors: 5, chunks: 5, sources: 1 }).changedAt).toBeUndefined()
    expect(read(1_000, { vectors: 5, chunks: 5, sources: 1 }).changedAt).toBeUndefined()
    expect(read(2_000, { vectors: 6, chunks: 6, sources: 1 }).changedAt).toBe(START + 2_000)
    expect(read(5_000, { vectors: 6, chunks: 6, sources: 1 }).changedAt).toBe(START + 2_000)
    expect(read(6_000, { vectors: 6, chunks: 6, sources: 2 }).changedAt).toBe(START + 6_000)
  })
})
