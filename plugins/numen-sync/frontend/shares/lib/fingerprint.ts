import { t } from '../../lib/t'

const SHORT_GROUPS = 3

/** The first groups of a fingerprint, enough to tell two people apart, with an ellipsis when cut. */
export function getShortFingerprint(fingerprint: string): string {
  const groups = fingerprint.trim().split(/\s+/)
  if (groups.length <= SHORT_GROUPS) return groups.join(' ')
  return `${groups.slice(0, SHORT_GROUPS).join(' ')}…`
}

/** The name of a device to show, with its short fingerprint. */
export function getDeviceLabel(name: string, fullFingerprint: string): string {
  const fingerprint = getShortFingerprint(fullFingerprint)
  return name === ''
    ? t('shares.device', { fingerprint })
    : t('shares.namedDevice', { name, fingerprint })
}
