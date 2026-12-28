/**
 * The changes of the history as the table shows them: the rows, the change sets and the
 * choices of the source filter.
 */
import type {
  HistoryChange,
  HistoryErrorCode,
  HistorySource,
  RestoreErrorCode,
  UndoChangeSetOutcome,
} from '@numen/plugin-sdk'
import type { ChangeRow, HistoryItem, Choice } from '../types'
import { t } from './t'

/** How the times of the rows are written: the locale and the time zone, the machine's when absent. */
export interface TimeFormat {
  readonly locale?: string
  readonly timeZone?: string
}

const PLUGIN_PREFIX = 'plugin:'

const getSourceText = (change: HistoryChange): string => {
  if (change.changeSet !== '' && change.revertsChangeSet === '') return t('source.agent')
  if (change.caller === '') return t('source.you')
  return change.callerName === '' ? change.caller : change.callerName
}

const formatTime = (time: number, format: TimeFormat): string =>
  new Intl.DateTimeFormat(format.locale, {
    dateStyle: 'medium',
    timeStyle: 'short',
    timeZone: format.timeZone,
  }).format(time)

const createChangeRow = (change: HistoryChange, format: TimeFormat): ChangeRow => ({
  id: change.id,
  timeText: formatTime(change.time, format),
  path: change.path,
  pathBefore: change.pathBefore === change.path ? '' : change.pathBefore,
  actionText: t(`action.${change.kind}`),
  sourceText: getSourceText(change),
})

/**
 * The items of the table, newest first: each change of a change set goes under its set, which
 * stands where the newest of its changes is.
 */
export const groupChanges = (
  changes: readonly HistoryChange[],
  format: TimeFormat,
): readonly HistoryItem[] => {
  const items: HistoryItem[] = []
  const sets = new Map<string, ChangeRow[]>()
  for (const change of changes) {
    const row = createChangeRow(change, format)
    if (change.changeSet === '') {
      items.push({ kind: 'change', key: `change:${change.id}`, row })
      continue
    }
    const rows = sets.get(change.changeSet)
    if (rows) {
      rows.push(row)
      continue
    }
    const started = [row]
    sets.set(change.changeSet, started)
    items.push({
      kind: 'changeSet',
      key: `set:${change.changeSet}`,
      changeSet: change.changeSet,
      rows: started,
      isUndo: change.revertsChangeSet !== '',
      isUndone: change.isReverted,
    })
  }
  return items
}

/**
 * The choices of the source filter: every source, the person, agents, plugins, and each plugin
 * named in `plugins` by its id and name.
 */
export const listSourceChoices = (plugins: ReadonlyMap<string, string>): readonly Choice[] => [
  { id: 'all', text: t('source.all') },
  { id: 'person', text: t('source.you') },
  { id: 'agent', text: t('source.agent') },
  { id: 'plugin', text: t('source.plugins') },
  ...[...plugins].map(([id, name]) => ({ id: `${PLUGIN_PREFIX}${id}`, text: name })),
]

/** The plugins that made changes outside a change set, by id, with their names. */
export const addPlugins = (
  known: ReadonlyMap<string, string>,
  changes: readonly HistoryChange[],
): ReadonlyMap<string, string> => {
  const plugins = new Map(known)
  for (const change of changes) {
    if (change.caller !== '' && change.changeSet === '') {
      plugins.set(change.caller, change.callerName === '' ? change.caller : change.callerName)
    }
  }
  return plugins
}

/** The source and the plugin a choice of the source filter keeps. */
export const parseSourceChoice = (
  id: string,
): { readonly source: HistorySource; readonly caller: string } => {
  if (id.startsWith(PLUGIN_PREFIX))
    return { source: 'plugin', caller: id.slice(PLUGIN_PREFIX.length) }
  if (id === 'person' || id === 'agent' || id === 'plugin') return { source: id, caller: '' }
  return { source: 'all', caller: '' }
}

/** Why the history was not read or a change set not undone, in words. */
export const describeHistoryFailure = (code: HistoryErrorCode): string =>
  t(`historyFailure.${code}`)

/** Why a change was not undone, in words. */
export const describeRestoreFailure = (code: RestoreErrorCode): string => t(`undoFailure.${code}`)

/** What an undo of a change set did, in words: the files undone, then the files kept. */
export const describeSetOutcome = (outcome: UndoChangeSetOutcome): string => {
  const undone = outcome.undone.join(', ')
  const kept = outcome.kept.join(', ')
  if (undone !== '' && kept !== '') return t('undo.setUndoneAndKept', { undone, kept })
  if (undone !== '') return t('undo.setUndone', { undone })
  return kept === '' ? t('undo.setNothing') : t('undo.setKept', { kept })
}
