/**
 * The history of the vaults in memory, listed as HistoryService of the core lists it: the changes of one vault, newest
 * first, a page at a time.
 */
import { HISTORY_SOURCE, WIRE_ERROR_CODE, type HistoryClient } from '@numen/core-client'
import { getNow } from '@numen/ui'

type ListRequest = Required<Parameters<HistoryClient['listChanges']>[0]>

/** What a write did to a file. `pathBefore` is where a move or a removal found it. */
export interface HistoryWrite {
  readonly kind: 'write' | 'create' | 'move' | 'remove'
  readonly path: string
  readonly pathBefore?: string
}

const PAGE_SIZE = 200

/** A history that keeps the writes added to it for a run of the agent, or for the person when the run is empty. */
export function createRunHistory(vaultId: string) {
  const entries: Array<
    HistoryWrite & {
      readonly id: bigint
      readonly changeSet: string
      readonly timeUnixMs: bigint
      isReverted?: boolean
    }
  > = []
  return {
    add: (run: string, writes: readonly HistoryWrite[]): void => {
      for (const write of writes) {
        const id = BigInt(entries.length + 1)
        entries.push({ ...write, changeSet: run, id, timeUnixMs: BigInt(getNow()) })
      }
    },
    /** Lists the entries of the run as undone, as the core does once an undo has written. */
    revert: (run: string): void => {
      for (const entry of entries) {
        if (entry.changeSet === run) entry.isReverted = true
      }
    },
    listChanges: (request: Pick<ListRequest, 'vaultId' | 'before' | 'limit' | 'source'>) => {
      if (request.vaultId !== vaultId) return { error: WIRE_ERROR_CODE.NOT_FOUND }
      const isOfAgent = request.source === HISTORY_SOURCE.AGENT
      const isOlder = (id: bigint): boolean => request.before === 0n || id < request.before
      const size = request.limit > 0 ? Math.min(request.limit, PAGE_SIZE) : PAGE_SIZE
      return {
        changes: entries
          .filter((entry) => isOlder(entry.id) && (!isOfAgent || entry.changeSet !== ''))
          .reverse()
          .slice(0, size),
      }
    },
  }
}
