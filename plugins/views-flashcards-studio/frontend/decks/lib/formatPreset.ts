/** The texts of a preset on this screen: its goal, its day, and why it schedules nothing. */
import { StopReason } from '../../lib/stop'
import { formatStopReasonMessage } from '../../lib/wire/stop'
import { formatPercent } from '@numen/ui'
import { t } from '../../lib/t'
import { parseDay, countDays } from '../../lib/day'

import { isSpent } from './progress'
import type { Preset, Settings } from './types'

/**
 * How many cards starting a session on this preset would present, which is what
 * its decks still have due today, or the reason it would present none.
 *
 * It is the count the session itself will ask, so it is printed as is.
 */
export const getLeftWords = (one: Preset): string => {
  if (one.cards > 0) return t('preset.cards', { count: Math.round(one.cards) })
  return isSpent(one) ? t('decks.limitReached') : t('decks.nothingDue')
}

/**
 * Why a preset schedules nothing today, in the words to show, and empty while
 * it schedules something.
 *
 * The verdict is the core's: it is what the session hands its cards out by. Two
 * of the reasons name a day, and the settings carry the one a date aimed at.
 */
export const getStoppedWords = (
  why: StopReason,
  settings: Settings | null,
  today: string,
): string =>
  formatStopReasonMessage(why, {
    day: why === StopReason.PAST_DAY && settings?.byDate ? getDayWords(settings.byDate) : undefined,
    weekday: why === StopReason.NO_LOAD ? getWeekdayWords(today) : undefined,
  })

/**
 * The goal of a preset in a few words. A day is formatted for reading and not as
 * the file writes it.
 */
export const getGoalWords = (settings: Settings, today: string): string => {
  switch (settings.goal) {
    case 'retention':
      return t('preset.remembered', { share: formatPercent(settings.retention) })
    case 'date': {
      if (!settings.byDate) return formatStopReasonMessage(StopReason.NO_DAY)
      const daysLeft = countDays(today, settings.byDate)
      if (daysLeft <= 0) return t('decks.goalBy', { day: getDayWords(settings.byDate) })
      return t('preset.daysTo', { count: daysLeft, day: getDayWords(settings.byDate) })
    }
    case 'minutes':
      if (settings.minutesADay === 0) return formatStopReasonMessage(StopReason.NO_MINUTES)
      return t('preset.minutesADay', { count: Math.round(settings.minutesADay) })
  }
}

/** A day formatted for reading, without the current year. */
const short = new Intl.DateTimeFormat(undefined, { day: 'numeric', month: 'long' })

const getDayWords = (day: string): string => short.format(parseDay(day))

/** The day of the week a day falls on, by its name. */
const weekday = new Intl.DateTimeFormat(undefined, { weekday: 'long' })

const getWeekdayWords = (day: string): string => weekday.format(parseDay(day))
