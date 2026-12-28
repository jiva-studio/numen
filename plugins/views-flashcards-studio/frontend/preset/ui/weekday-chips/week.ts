/** The seven days, with their display and full names. */

import { t } from '../../../lib/t'

/** What a day is called. */
export interface DayName {
  readonly id: string
  readonly short: string
  readonly long: string
}

/** One day as the row renders it: its name, and its fill level. */
export interface Day extends DayName {
  readonly level: number
}

const DAYS = ['mon', 'tue', 'wed', 'thu', 'fri', 'sat', 'sun'] as const

/** The week, starting on Monday. */
export const WEEK: readonly DayName[] = DAYS.map((id) => ({
  id,
  get short() {
    return t(`preset.weekdays.${id}.short`)
  },
  get long() {
    return t(`preset.weekdays.${id}.long`)
  },
}))

/**
 * The fill of a chip, which is the level clamped to the range from empty to
 * full. A level outside that range cannot be displayed, and the figure shown and
 * the colour drawn are derived from this one number.
 */
export const getFill = (level: number): number => Math.min(Math.max(level, 0), 1)

/** The fill of a chip, as a percentage string. */
export const getFillPercent = (level: number): string => `${Math.round(getFill(level) * 100)}%`

/**
 * getMenuLevels returns the levels offered in a menu. A level in force that the
 * levels do not contain is added at its sorted position among them, so a day
 * always has its own level among the choices. When no level is in force the
 * levels are returned unchanged.
 */
export const getMenuLevels = (
  levels: readonly number[],
  inForce: number | null,
): readonly number[] => {
  if (inForce === null || levels.includes(inForce)) return levels
  const index = levels.findIndex((one) => one > inForce)
  if (index < 0) return [...levels, inForce]
  return [...levels.slice(0, index), inForce, ...levels.slice(index)]
}
