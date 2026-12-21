/**
 * The changes of the history as the table shows them: the rows, the groups of agent runs and the
 * choices of the source filter.
 */
import type {
  HistoryChange,
  HistoryKind,
  HistorySource,
  RestoreErrorCode,
  UndoRunOutcome,
} from '@numen/plugin-sdk'
import type { ChangeRow, HistoryItem, Choice } from '../types'
import { WORDS } from '../words'

/** How the times of the rows are written: the locale and the time zone, the machine's when absent. */
export interface TimeFormat {
  readonly locale?: string
  readonly timeZone?: string
}

const ACTIONS: Readonly<Record<HistoryKind, string>> = {
  write: WORDS.actionWrite,
  create: WORDS.actionCreate,
  move: WORDS.actionMove,
  remove: WORDS.actionRemove,
}

const PLUGIN_PREFIX = 'plugin:'

/** Who made the change: an agent run, the person, or the plugin by its name. */
export const getSourceText = (change: HistoryChange): string => {
  if (change.run !== '') return WORDS.sourceAgent
  if (change.caller === '') return WORDS.sourceYou
  return change.callerName === '' ? change.caller : change.callerName
}

export const formatTime = (time: number, format: TimeFormat): string =>
  new Intl.DateTimeFormat(format.locale, {
    dateStyle: 'medium',
    timeStyle: 'short',
    timeZone: format.timeZone,
  }).format(time)

export const createChangeRow = (change: HistoryChange, format: TimeFormat): ChangeRow => ({
  id: change.id,
  timeText: formatTime(change.time, format),
  path: change.path,
  pathBefore: change.pathBefore === change.path ? '' : change.pathBefore,
  actionText: ACTIONS[change.kind],
  sourceText: getSourceText(change),
})

/**
 * The items of the table, newest first: each change of an agent run goes under its run, which
 * stands where the newest of its changes is.
 */
export const groupChanges = (
  changes: readonly HistoryChange[],
  format: TimeFormat,
): readonly HistoryItem[] => {
  const items: HistoryItem[] = []
  const runs = new Map<string, ChangeRow[]>()
  for (const change of changes) {
    const row = createChangeRow(change, format)
    if (change.run === '') {
      items.push({ kind: 'change', key: `change:${change.id}`, row })
      continue
    }
    const rows = runs.get(change.run)
    if (rows) {
      rows.push(row)
      continue
    }
    const started = [row]
    runs.set(change.run, started)
    items.push({ kind: 'run', key: `run:${change.run}`, run: change.run, rows: started })
  }
  return items
}

/**
 * The choices of the source filter: every source, the person, agents, plugins, and each plugin
 * named in `plugins` by its id and name.
 */
export const listSourceChoices = (
  plugins: ReadonlyMap<string, string>,
): readonly Choice[] => [
  { id: 'all', text: WORDS.sourceAll },
  { id: 'person', text: WORDS.sourceYou },
  { id: 'agent', text: WORDS.sourceAgent },
  { id: 'plugin', text: WORDS.sourcePlugins },
  ...[...plugins].map(([id, name]) => ({ id: `${PLUGIN_PREFIX}${id}`, text: name })),
]

/** The plugins that made changes outside an agent run, by id, with their names. */
export const addPlugins = (
  known: ReadonlyMap<string, string>,
  changes: readonly HistoryChange[],
): ReadonlyMap<string, string> => {
  const plugins = new Map(known)
  for (const change of changes) {
    if (change.caller !== '' && change.run === '') {
      plugins.set(change.caller, change.callerName === '' ? change.caller : change.callerName)
    }
  }
  return plugins
}

/** The source and the plugin a choice of the source filter keeps. */
export const parseSourceChoice = (
  id: string,
): { readonly source: HistorySource; readonly caller: string } => {
  if (id.startsWith(PLUGIN_PREFIX)) return { source: 'plugin', caller: id.slice(PLUGIN_PREFIX.length) }
  if (id === 'person' || id === 'agent' || id === 'plugin') return { source: id, caller: '' }
  return { source: 'all', caller: '' }
}

const RESTORE_FAILURES: Readonly<Record<RestoreErrorCode, string>> = {
  changedSince: WORDS.changedSince,
  contentNotKept: WORDS.contentNotKept,
  notFound: WORDS.notFound,
  alreadyExists: WORDS.alreadyExists,
  permissionDenied: WORDS.permissionDenied,
}

/** Why a change was not undone, in words. */
export const describeRestoreFailure = (code: RestoreErrorCode): string => RESTORE_FAILURES[code]

/** What an undo of a run did, in words: the files undone, then the files kept. */
export const describeRunOutcome = (outcome: UndoRunOutcome): string => {
  const parts = [
    ...(outcome.undone.length > 0 ? [WORDS.runUndone(outcome.undone)] : []),
    ...(outcome.kept.length > 0 ? [WORDS.runKept(outcome.kept)] : []),
  ]
  return parts.length === 0 ? WORDS.runNothing : parts.join('. ')
}
