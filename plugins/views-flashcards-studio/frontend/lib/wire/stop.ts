/**
 * Why a preset schedules nothing, as a clause to display after text that
 * identifies the preset.
 */
import { StopReason } from '../stop'
import { t } from '../t'

/** The day and the weekday as a window words them; a reason that names a day reads them. */
export interface StopDetail {
  readonly day?: string | undefined
  readonly weekday?: string | undefined
}

/** The clause for a reason, and empty for a preset that schedules something. */
export const formatStopReasonMessage = (reason: StopReason, detail: StopDetail = {}): string => {
  switch (reason) {
    case StopReason.NO_MINUTES:
      return t('stop.noMinutes')
    case StopReason.NO_CARDS:
      return t('stop.noCards')
    case StopReason.NO_DAY:
      return t('stop.noDay')
    case StopReason.PAST_DAY:
      return detail.day ? t('stop.pastDay', { day: detail.day }) : t('stop.pastTarget')
    case StopReason.NO_LOAD:
      return detail.weekday
        ? t('stop.noLoadOn', { weekday: detail.weekday })
        : t('stop.noLoadToday')
    case StopReason.NO_WEEK:
      return t('stop.noLoad')
    default:
      return ''
  }
}
