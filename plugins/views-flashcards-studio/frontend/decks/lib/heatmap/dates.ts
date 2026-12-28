/**
 * A day, formatted in the language of the application.
 *
 * Nothing here contains a month name: the formatting comes from `Intl`, so a
 * date is displayed in that language.
 */

import { getDateLocale } from '@numen/ui'
import { parseDay } from '../../../lib/day'

/** A day formatted as the language writes a date. */
export const formatDayName = (day: string): string =>
  new Intl.DateTimeFormat(getDateLocale(), { dateStyle: 'medium' }).format(parseDay(day))
