/**
 * A day, formatted in the language of the application.
 *
 * Nothing here contains a month name: the formatting comes from `Intl`, so a
 * date is displayed in that language.
 */

import { getLanguage } from '@numen/ui'
import { parseDay } from '../../../lib/day'

/** A day formatted as the language writes a date. */
export const formatDayName = (day: string): string =>
  new Intl.DateTimeFormat(getLanguage(), { dateStyle: 'medium' }).format(parseDay(day))
