/** The notes a run of the agent changed, read from the history of the core. */
import { HISTORY_SOURCE, type HistoryClient } from '@numen/core-client'
import { asFailure, asValue, type Result } from '@numen/result'
import { formatError, formatErrorCode } from '@/shared/api/errors'
import type { Reply, TurnChange } from '../lib/chat'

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

async function listRunEntries(
  history: Pick<HistoryClient, 'listChanges'>,
  { vaultId, run, startedAt }: AgentRun,
): Promise<Result<readonly HistoryEntry[], string>> {
  const entries: HistoryEntry[] = []
  const isOlder = (entry: HistoryEntry): boolean =>
    entry.run !== run && Number(entry.timeUnixMs) < startedAt
  let before = 0n
  for (;;) {
    const page = await history.listChanges({
      vaultId,
      source: HISTORY_SOURCE.AGENT,
      before,
      limit: PAGE_SIZE,
    })
    if (page.error) return asFailure(formatErrorCode(page.error))
    entries.push(...page.changes.filter((entry) => entry.run === run))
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

async function listRunChanges(
  history: Pick<HistoryClient, 'listChanges'>,
  run: AgentRun,
): Promise<Result<readonly TurnChange[], string>> {
  try {
    const entries = await listRunEntries(history, run)
    if (!entries.ok) return entries
    return asValue(entries.value.reduceRight<readonly TurnChange[]>(addEntry, []))
  } catch (error) {
    return asFailure(formatError(error))
  }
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
  const changes = await listRunChanges(history, run)
  if (!changes.ok) return hasChanged ? { run: run.run } : undefined
  return changes.value.length > 0 ? { changes: changes.value, run: run.run } : undefined
}
