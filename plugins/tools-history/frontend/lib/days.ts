/**
 * The changes of the history by day: the changes of one change set under one row, and consecutive
 * edits of one file as one row.
 */
import type { HistoryChange, HistoryKind } from '@numen/plugin-sdk'

/** One row of a file: its newest change, and the oldest one the row stands for. */
export interface FileChange {
  readonly change: HistoryChange
  readonly first: HistoryChange
}

/** A change set, or the edits of one file on their own. */
export interface DayItem {
  readonly key: string
  readonly isSet: boolean
  readonly files: readonly FileChange[]
}

export interface HistoryDay {
  readonly start: number
  readonly items: readonly DayItem[]
}

const getDayStart = (time: number): number => new Date(time).setHours(0, 0, 0, 0)

const canJoin = (newer: HistoryChange, older: HistoryChange): boolean =>
  newer.path === older.path &&
  newer.caller === older.caller &&
  newer.kind === 'write' &&
  (older.kind === 'write' || older.kind === 'create')

function addChange(files: readonly FileChange[], change: HistoryChange): readonly FileChange[] {
  const at = files.findIndex(({ first }) => canJoin(first, change))
  if (at < 0) return [...files, { change, first: change }]
  return files.map((file, index) => (index === at ? { ...file, first: change } : file))
}

/** The row the change goes to, or -1 for a new one. An edit on its own joins only the change listed right before it. */
function findItem(
  items: readonly DayItem[],
  change: HistoryChange,
  previous: HistoryChange | undefined,
): number {
  if (change.changeSet !== '') return items.findIndex((item) => item.key === change.changeSet)
  const isSame = previous?.changeSet === '' && canJoin(previous, change)
  return isSame ? items.length - 1 : -1
}

function groupDay(changes: readonly HistoryChange[]): readonly DayItem[] {
  const items: DayItem[] = []
  for (const [index, change] of changes.entries()) {
    const at = findItem(items, change, changes[index - 1])
    const item = items[at]
    if (item) {
      items[at] = { ...item, files: addChange(item.files, change) }
      continue
    }
    items.push({
      key: change.changeSet || String(change.id),
      isSet: change.changeSet !== '',
      files: [{ change, first: change }],
    })
  }
  return items
}

export function groupByDay(changes: readonly HistoryChange[]): readonly HistoryDay[] {
  const days = new Map<number, HistoryChange[]>()
  for (const change of changes) {
    const start = getDayStart(change.time)
    days.set(start, [...(days.get(start) ?? []), change])
  }
  return [...days].map(([start, made]) => ({ start, items: groupDay(made) }))
}

export const getFileKind = ({ change, first }: FileChange): HistoryKind =>
  first.kind === 'create' ? 'create' : change.kind

export const getFilePath = ({ change }: FileChange): string =>
  change.kind === 'remove' ? change.pathBefore || change.path : change.path
