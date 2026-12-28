import { getLanguage } from '@numen/ui'
import { t } from '../../lib/t'

const MS_PER_MINUTE = 60_000
const MINUTES_PER_HOUR = 60
const HOURS_PER_DAY = 24
const DAYS_PER_WEEK = 7

/** The time since a sync in plain words: minutes, hours, days, and a date from a week on. */
export function formatLastSync(syncedAt: Date, now: Date): string {
  const minutes = Math.floor((now.getTime() - syncedAt.getTime()) / MS_PER_MINUTE)
  if (minutes < 1) return t('lastSync.justNow')
  if (minutes < MINUTES_PER_HOUR) return t('lastSync.minutesAgo', { count: minutes })
  const hours = Math.floor(minutes / MINUTES_PER_HOUR)
  if (hours < HOURS_PER_DAY) return t('lastSync.hoursAgo', { count: hours })
  const days = Math.floor(hours / HOURS_PER_DAY)
  if (days === 1) return t('lastSync.yesterday')
  if (days < DAYS_PER_WEEK) return t('lastSync.daysAgo', { count: days })
  return new Intl.DateTimeFormat(getLanguage(), {
    day: 'numeric',
    month: 'short',
    year: 'numeric',
  }).format(syncedAt)
}
