/**
 * Words and dates the update popover shows for a release.
 */
import { getDateLocale } from '@numen/ui'
import type { Platform } from '../types'
import { t } from './t'

/** Formats an ISO 8601 timestamp for display; empty where the timestamp is missing or invalid. */
export function formatReleaseDate(
  isoDate: string | undefined,
  locale: string = getDateLocale(),
): string {
  if (!isoDate) return ''
  const date = new Date(isoDate)
  if (Number.isNaN(date.valueOf())) return ''
  return date.toLocaleDateString(locale, { day: 'numeric', month: 'long', year: 'numeric' })
}

/** The instruction to install an update on the platform. */
export function getPlatformMessage(platform: Platform): string {
  return t(`platform.${platform}`)
}
