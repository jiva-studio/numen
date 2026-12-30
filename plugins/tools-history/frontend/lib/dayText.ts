/** The texts of the rows of the History tab of the phone. */
import { getFileKind, getFilePath, getFilePathBefore, type DayItem, type FileChange } from './days'
import { t } from './t'

const getFolder = (path: string): string => path.slice(0, Math.max(path.lastIndexOf('/'), 0))

const getFileName = (path: string): string =>
  path.slice(path.lastIndexOf('/') + 1).replace(/\.md$/, '')

/** The day that starts at `start`, named as seen at `now`. */
export function formatDay(start: number, now: number, locale: string): string {
  const today = new Date(now)
  const thisYear = today.getFullYear()
  const getStart = (daysAgo: number): number =>
    new Date(thisYear, today.getMonth(), today.getDate() - daysAgo).getTime()
  if (start === getStart(0)) return t('phone.today')
  if (start === getStart(1)) return t('phone.yesterday')
  return new Intl.DateTimeFormat(locale, {
    weekday: 'long',
    day: 'numeric',
    month: 'long',
    ...(new Date(start).getFullYear() === thisYear ? {} : { year: 'numeric' }),
  }).format(start)
}

export const formatClock = (time: number, locale: string): string =>
  new Intl.DateTimeFormat(locale, { timeStyle: 'short' }).format(time)

function getActionText(file: FileChange): string {
  const kind = getFileKind(file)
  if (kind !== 'move') return t(`phone.${kind}`)
  const { path } = file.change
  const pathBefore = getFilePathBefore(file)
  return getFolder(path) === getFolder(pathBefore)
    ? t('phone.renamed', { name: getFileName(pathBefore) })
    : t('phone.moved', { folder: getFolder(pathBefore) || t('phone.topFolder') })
}

export function getFileMeta(file: FileChange): string {
  const { caller, callerName, changeSet } = file.change
  const action = getActionText(file)
  return caller && !changeSet ? `${action} · ${callerName || caller}` : action
}

export const getTitle = (file: FileChange): string => getFileName(getFilePath(file))

export function getRunTitle({ files }: DayItem): string {
  const isUndo = files.some(({ change }) => change.revertsChangeSet !== '')
  return t(isUndo ? 'phone.undoRun' : 'phone.agentRun', { count: files.length })
}
