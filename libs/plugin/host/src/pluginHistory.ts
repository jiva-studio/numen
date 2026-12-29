/**
 * The history of the vaults, read and restored by plugins over HistoryService.
 */
import {
  createStreamReader,
  HISTORY_SOURCE,
  WIRE_ERROR_CODE,
  type HistoryClient,
} from '@numen/core-client'
import type {
  HistoryChange,
  HistoryHost,
  HistoryKind,
  HistorySource,
  RestoreErrorCode,
} from '@numen/plugin-sdk'
import { asFailure, asValue, formatErrorCodeMessage, ReportedError } from '@numen/result'

const SOURCES: Readonly<
  Record<HistorySource, (typeof HISTORY_SOURCE)[keyof typeof HISTORY_SOURCE]>
> = {
  all: HISTORY_SOURCE.UNSPECIFIED,
  person: HISTORY_SOURCE.PERSON,
  agent: HISTORY_SOURCE.AGENT,
  plugin: HISTORY_SOURCE.PLUGIN,
}

const KINDS: ReadonlySet<string> = new Set<HistoryKind>(['write', 'create', 'move', 'remove'])

const toKind = (kind: string): HistoryKind => (KINDS.has(kind) ? (kind as HistoryKind) : 'write')

const RESTORE_FAILURES: ReadonlyMap<number, { error: RestoreErrorCode; message: string }> = new Map(
  [
    [
      WIRE_ERROR_CODE.CHANGED,
      { error: 'changedSince', message: 'the file changed after this change' },
    ],
    [
      WIRE_ERROR_CODE.UNREADABLE,
      { error: 'contentNotKept', message: 'the content before was not kept' },
    ],
    [
      WIRE_ERROR_CODE.NOT_FOUND,
      { error: 'notFound', message: 'the change or the file is not there' },
    ],
    [
      WIRE_ERROR_CODE.ALREADY_EXISTS,
      { error: 'alreadyExists', message: 'another file is in its place' },
    ],
  ],
)

const getFailure = (code: number) =>
  code === WIRE_ERROR_CODE.NOT_FOUND
    ? asFailure({ error: 'notFound' as const, message: 'the vault is not on the list' })
    : asFailure({ error: 'invalid' as const, message: 'the request is invalid' })

function watchRevisions(client: HistoryClient, vaultId: string, handler: () => void) {
  const controller = new AbortController()
  const follow = createStreamReader({
    isOpen: () => !controller.signal.aborted,
    setLost: () => undefined,
  })
  let seen: bigint | undefined
  follow(
    () => client.watchChanges({ vaultId }, { signal: controller.signal }),
    ({ revision }) => {
      if (revision === seen) return
      seen = revision
      handler()
    },
  ).catch(() => undefined)
  return { dispose: () => controller.abort() }
}

/** The history a plugin reads and restores, over the client of the window. */
export const createPluginHistory = (client: HistoryClient): HistoryHost => ({
  listChanges: async (query) => {
    const answer = await client.listChanges({
      vaultId: query.vaultId,
      before: BigInt(query.before ?? 0),
      limit: query.limit ?? 0,
      path: query.path ?? '',
      source: SOURCES[query.source ?? 'all'],
      caller: query.caller ?? '',
    })
    if (answer.error !== WIRE_ERROR_CODE.UNSPECIFIED) return getFailure(answer.error)
    return asValue(
      answer.changes.map((one): HistoryChange => ({
        id: Number(one.id),
        time: Number(one.timeUnixMs),
        kind: toKind(one.kind),
        path: one.path,
        pathBefore: one.pathBefore,
        caller: one.caller,
        callerName: one.callerName,
        changeSet: one.changeSet,
        revertsChangeSet: one.revertsChangeSet,
        isReverted: one.isReverted,
      })),
    )
  },
  watchChanges: (vaultId, handler) => watchRevisions(client, vaultId, handler),
  restoreChange: async (vaultId, id) => {
    const answer = await client.restoreChange({ vaultId, id: BigInt(id) })
    if (answer.error === WIRE_ERROR_CODE.UNSPECIFIED) return asValue(undefined)
    const failure = RESTORE_FAILURES.get(answer.error)
    if (failure === undefined) throw new ReportedError(formatErrorCodeMessage(answer.error))
    return asFailure(failure)
  },
  undoChangeSet: async (vaultId, changeSet) => {
    const answer = await client.undoChangeSet({ vaultId, changeSet })
    if (answer.error !== WIRE_ERROR_CODE.UNSPECIFIED) return getFailure(answer.error)
    return asValue({ undone: answer.undone, kept: answer.kept })
  },
})
