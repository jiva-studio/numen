import { formatBytesOf } from '@numen/ui'
import type { PhoneIdentity } from '@/entities/identity'
import type { Subscription } from '@/entities/subscription'
import { getResetDay, type Usage } from '@/entities/usage'
import { t } from '@/shared/lib/t'

/**
 * What the tile over the vaults is made of. The identity is undefined for none and null while it is not read; the
 * subscription is null for none and undefined while it is not known, and `planName` is empty until the plans are read.
 */
interface AccountSources {
  readonly identity: PhoneIdentity | null | undefined
  readonly subscription: Subscription | null | undefined
  readonly planName: string
  readonly usage: Usage | undefined
}

/** The tile over the vaults: its two lines, whether the allowance is used up, and the section of the settings it opens. */
export interface AccountTile {
  readonly title: string
  readonly detail: string
  readonly isUsedUp: boolean
  readonly section: 'account' | 'subscription'
}

const isAllowanceUsedUp = (usage: Usage | undefined): boolean => usage !== undefined && usage.percent >= 100

/** The plan of the identity with its used allowance and storage, or the offer to sync on a phone without an identity. */
export function getAccountTile({ identity, subscription, planName, usage }: AccountSources): AccountTile {
  if (identity === undefined) {
    return { title: t('vaults.turnOnSync'), detail: t('vaults.turnOnSyncHint'), isUsedUp: false, section: 'account' }
  }
  const paid = subscription && subscription.state !== 'expired' ? subscription : null
  const storage = paid ? formatBytesOf(paid.usedBytes, paid.quotaBytes) : ''
  return {
    title: getTitle(subscription, paid === null, planName),
    detail: [getUsageText(usage), storage].filter((one) => one !== '').join(' · '),
    isUsedUp: isAllowanceUsedUp(usage),
    section: 'subscription',
  }
}

function getTitle(subscription: Subscription | null | undefined, isFree: boolean, planName: string): string {
  if (subscription !== undefined && isFree) return t('vaults.freePlan')
  return planName === '' ? t('settings.sections.subscription.title') : t('vaults.plan', { name: planName })
}

function getUsageText(usage: Usage | undefined): string {
  if (!usage) return ''
  return isAllowanceUsedUp(usage)
    ? t('vaults.usedUp', { day: getResetDay(usage) })
    : t('vaults.used', { percent: usage.percent })
}
