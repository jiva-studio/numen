/**
 * The stats the view shows, from what the host reads of the index and what the meter derives.
 */
import type { IndexStats } from '@numen/plugin-sdk'
import type { Stats } from '../types'
import { groupByKind } from './kinds'
import type { MeterCounts, MeterReading } from './meter'

/** The counts of the index the meter watches. */
export function getMeterCounts(raw: IndexStats): MeterCounts {
  return { vectors: raw.vectorCount, chunks: raw.chunkCount, sources: raw.sourceCount }
}

/** The stats of the view: the counts and sizes of the index, by kind, with the speed and the last change. */
export function createStats(raw: IndexStats, reading: MeterReading): Stats {
  return {
    vectors: raw.vectorCount,
    chunks: raw.chunkCount,
    waiting: Math.max(0, raw.chunkCount - raw.vectorCount),
    sources: raw.sourceCount,
    kinds: groupByKind(raw.extensions),
    model: raw.model,
    recipe: raw.recipe,
    dimensions: raw.dimensions,
    ...(reading.speed === undefined ? {} : { speed: reading.speed }),
    ...(reading.changedAt === undefined
      ? {}
      : { changedAt: new Date(reading.changedAt).toISOString() }),
    databaseBytes: raw.databaseBytes,
    vectorBytes: raw.vectorBytes,
  }
}
