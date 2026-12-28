import { t } from '../../lib/t'

/** How long a link still works, as "10 min" or "2 h". */
export const getTimeLeftText = (expiresAt: string, now: number): string => {
  const minutes = Math.max(0, Math.ceil((new Date(expiresAt).getTime() - now) / 60_000))
  return minutes < 60
    ? t('share.minutes', { count: minutes })
    : t('share.hours', { count: Math.ceil(minutes / 60) })
}
