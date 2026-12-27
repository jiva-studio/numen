/**
 * The changes HistoryService of the core answers, as its handler writes them
 * (libs/core/kernel/adapter/window/history).
 */
import { getNow } from '@numen/ui'

/** What a write did to a file. `pathBefore` is where a move or a removal found it. */
export interface HistoryWrite {
  readonly kind: 'write' | 'create' | 'move' | 'remove'
  readonly path: string
  readonly pathBefore?: string
}

/** The changes a run of the agent made, the newest first, numbered from `firstId` in the order they were made. */
export const createHistoryChanges = (
  run: string,
  writes: readonly HistoryWrite[],
  firstId = 1,
) =>
  writes
    .map((write, at) => ({
      ...write,
      changeSet: run,
      id: BigInt(firstId + at),
      timeUnixMs: BigInt(getNow()),
    }))
    .reverse()
