/**
 * The changes of the history by day: the changes of one change set under one row with a row for each
 * file, and consecutive edits of one file as one row.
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

const getPathBefore = ({ kind, path, pathBefore }: HistoryChange): string =>
  kind === 'move' || kind === 'remove' ? pathBefore || path : path

/** Whether `older` left the file that `newer` changed: the same path, followed through moves. */
function isSameFile(newer: HistoryChange, older: HistoryChange): boolean {
  const path = getPathBefore(newer)
  if (older.kind === 'remove' && older.pathBefore === path) return true
  return newer.kind !== 'create' && older.path === path
}

function addChange(files: readonly FileChange[], change: HistoryChange): readonly FileChange[] {
  const at = files.findIndex(({ first }) => isSameFile(first, change))
  if (at < 0) return [...files, { change, first: change }]
  return files.map((file, index) => (index === at ? { ...file, first: change } : file))
}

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

/** The path the file had before the changes the row stands for. */
export const getFilePathBefore = ({ first }: FileChange): string => getPathBefore(first)

/** What the changes of the row did to the file together. */
export function getFileKind(file: FileChange): HistoryKind {
  const { change, first } = file
  if (change === first || change.kind === 'remove') return change.kind
  if (first.kind === 'create') return 'create'
  return getFilePathBefore(file) === change.path ? 'write' : 'move'
}

export const getFilePath = ({ change }: FileChange): string =>
  change.kind === 'remove' ? change.pathBefore || change.path : change.path
