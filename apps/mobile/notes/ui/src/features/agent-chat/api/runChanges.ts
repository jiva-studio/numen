/** The notes a run of the agent changed, read from the history of the core. */
import { HISTORY_SOURCE, type HistoryClient } from '@numen/core-client'
import { asFailure, asValue, type Result } from '@numen/result'
import { formatError, formatErrorCode } from '@/shared/api/errors'
import { t } from '@/shared/lib/t'
import type { Agent, Reply, RunReplies, RunReply, TurnChange } from '../lib/chat'

/** A run of the agent in a vault, and when it started, in milliseconds since the Unix epoch. */
interface AgentRun {
  readonly vaultId: string
  readonly run: string
  readonly startedAt: number
}

type HistoryPage = Awaited<ReturnType<HistoryClient['listChanges']>>
type HistoryEntry = HistoryPage['changes'][number]

/** The most entries the core gives in one page. The pages are read from the newest until one is older than the run. */
const PAGE_SIZE = 200

/** Runs of the agent in a vault, and a time none of them started before. */
interface AgentRuns {
  readonly vaultId: string
  readonly runs: ReadonlySet<string>
  readonly startedAt: number
}

async function listRunEntries(
  history: Pick<HistoryClient, 'listChanges'>,
  { vaultId, runs, startedAt }: AgentRuns,
): Promise<Result<readonly HistoryEntry[], string>> {
  const entries: HistoryEntry[] = []
  const isOlder = (entry: HistoryEntry): boolean =>
    !runs.has(entry.changeSet) && Number(entry.timeUnixMs) < startedAt
  let before = 0n
  for (;;) {
    const page = await history.listChanges({
      vaultId,
      source: HISTORY_SOURCE.AGENT,
      before,
      limit: PAGE_SIZE,
    })
    if (page.error) return asFailure(formatErrorCode(page.error))
    entries.push(...page.changes.filter((entry) => runs.has(entry.changeSet)))
    const last = page.changes.at(-1)
    if (!last || page.changes.length < PAGE_SIZE || page.changes.some(isOlder))
      return asValue(entries)
    before = last.id
  }
}

const setChange = (
  changes: readonly TurnChange[],
  path: string,
  next: TurnChange,
): readonly TurnChange[] =>
  changes.some((change) => change.path === path)
    ? changes.map((change) => (change.path === path ? next : change))
    : [...changes, next]

function addEntry(changes: readonly TurnChange[], entry: HistoryEntry): readonly TurnChange[] {
  const { kind, path, pathBefore } = entry
  if (kind === 'remove')
    return setChange(changes, pathBefore, { path: pathBefore, isDeleted: true })
  if (kind !== 'move') return setChange(changes, path, { path })
  // A note moved to the path of a deleted one takes its place in the list.
  const others = changes.filter((change) => change.path !== path)
  return setChange(others, pathBefore, { path })
}

const getChanges = (entries: readonly HistoryEntry[]): readonly TurnChange[] =>
  entries.reduceRight<readonly TurnChange[]>(addEntry, [])

async function readEntries(
  history: Pick<HistoryClient, 'listChanges'>,
  asked: AgentRuns,
): Promise<Result<readonly HistoryEntry[], string>> {
  try {
    return await listRunEntries(history, asked)
  } catch (error) {
    return asFailure(formatError(error))
  }
}

async function readRunReplies(
  history: Pick<HistoryClient, 'listChanges'>,
  asked: AgentRuns,
): Promise<RunReplies> {
  const entries = await readEntries(history, asked)
  const replies = new Map<string, RunReply>()
  if (!entries.ok) return replies
  for (const run of asked.runs) {
    const written = entries.value.filter((entry) => entry.changeSet === run)
    const changes = getChanges(written)
    // An undo reverts every change the run had by then: a newest change that is not reverted was written after it.
    const undo = written[0]?.isReverted ? { isOffered: false, note: t('chat.undone') } : undefined
    if (changes.length > 0) replies.set(run, { changes, run, ...(undo ? { undo } : {}) })
  }
  return replies
}

/**
 * Reads each note the run changed once, in the order of its first change, and nothing when it changed none. When the
 * history cannot be read, a run that completed a change can still be undone.
 */
export async function readRunReply(
  history: Pick<HistoryClient, 'listChanges'>,
  run: AgentRun,
  hasChanged: boolean,
): Promise<Pick<Reply, 'changes' | 'run'> | undefined> {
  const entries = await readEntries(history, { ...run, runs: new Set([run.run]) })
  if (!entries.ok) return hasChanged ? { run: run.run } : undefined
  const changes = getChanges(entries.value)
  return changes.length > 0 ? { changes, run: run.run } : undefined
}

/** The runs of the agent over the history of the core: what they changed, and their undo. */
export function createRunApi(
  history: Pick<HistoryClient, 'listChanges' | 'undoChangeSet'>,
): Pick<Agent, 'readRunReplies' | 'undo'> {
  return {
    readRunReplies: (vaultId, runs, since) =>
      readRunReplies(history, { vaultId, runs: new Set(runs), startedAt: since }),
    undo: async (vaultId, run) => {
      try {
        const response = await history.undoChangeSet({ vaultId, changeSet: run })
        if (response.error) return asFailure(formatErrorCode(response.error))
        return asValue({ undone: response.undone, kept: response.kept })
      } catch {
        return asFailure(t('chat.undoFailed'))
      }
    },
  }
}
