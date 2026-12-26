import type { Failure, Result } from '@numen/result'

// HistoryKind is what a change did to a file.
export type HistoryKind = 'write' | 'create' | 'move' | 'remove'

// HistorySource is who made the changes a listing keeps: everyone, the person (no plugin and no
// agent run), an agent run, or plugins outside a run.
export type HistorySource = 'all' | 'person' | 'agent' | 'plugin'

// HistoryChange is one write through the core to a file of a vault. `time` is milliseconds since
// the Unix epoch. `pathBefore` is where a move or a removal found the file, empty otherwise.
// `caller` is the id of the plugin that made the change and `callerName` its name, both empty for
// the person, and `run` the agent run it was made for, empty outside a run. `isRunUndone` is set
// once an undo of that run has gone over the change.
export interface HistoryChange {
  readonly id: number
  readonly time: number
  readonly kind: HistoryKind
  readonly path: string
  readonly pathBefore: string
  readonly caller: string
  readonly callerName: string
  readonly run: string
  readonly isRunUndone: boolean
}

// HistoryQuery is which changes of a vault a listing returns, newest first: those older than the
// change `before` (all when left out), at most `limit` of them (at most 200), whose path or path
// before contains `path` ignoring case, made by `source`; `caller` narrows `plugin` to one plugin.
export interface HistoryQuery {
  readonly vaultId: string
  readonly before?: number
  readonly limit?: number
  readonly path?: string
  readonly source?: HistorySource
  readonly caller?: string
}

// UndoRunOutcome is what an undo of an agent run did: the files it gave back their state before
// the run, and the files it left as they are because they changed since.
export interface UndoRunOutcome {
  readonly undone: readonly string[]
  readonly kept: readonly string[]
}

// HistoryErrorCode is why a listing or an undo of a run did not happen: the vault is not on the
// list, the request is invalid, or the plugin lacks the permission.
export type HistoryErrorCode = 'notFound' | 'invalid' | 'permissionDenied'

// RestoreErrorCode is why a change was not restored: a later change of the file would be lost,
// the content before was not kept, the change, the vault or the file is not there, a file is in the
// place the file goes back to, or the plugin lacks history:write.
export type RestoreErrorCode =
  'changedSince' | 'contentNotKept' | 'notFound' | 'alreadyExists' | 'permissionDenied'

// HistoryHost is the history of the writes made to the vaults through the core.
export interface HistoryHost {
  // Lists a page of the changes of a vault, newest first. Requires `history:read`.
  listChanges(
    query: HistoryQuery,
  ): Promise<Result<readonly HistoryChange[], Failure<HistoryErrorCode>>>
  // Gives the file the state it had before the change, when the change is the latest of its file.
  // The writes of the restore are the person's. Requires `history:write`.
  restoreChange(vaultId: string, id: number): Promise<Result<void, Failure<RestoreErrorCode>>>
  // Gives the files an agent run wrote the state they had before it, leaving the files changed since.
  // Requires `history:write`.
  undoRun(vaultId: string, run: string): Promise<Result<UndoRunOutcome, Failure<HistoryErrorCode>>>
}
