/** The one list of what does not work on the phone, the worst first, each event once, also when two plugins report it. */
import type { PhoneIdentity } from '@/entities/identity'
import type { HealthLine } from '@/entities/plugin-health'
import { formatSubscriptionDate, type Subscription } from '@/entities/subscription'
import { t } from '@/shared/lib/t'

/**
 * What does not work: its title, a quieter text with the reason and what to do, the reason alone in one line for a
 * toast, the section of the settings that solves it, none when no page does, and the page under that section where the
 * fix starts.
 */
export interface Problem {
  readonly id: string
  readonly title: string
  readonly detail: string
  readonly reason?: string
  readonly tone: 'alarm' | 'caution' | 'info'
  readonly section?: 'account' | 'subscription' | 'sync'
  readonly page?: 'words'
}

/**
 * What the list is made of. `syncProblem` is why the identity or the synced vaults could not be read, empty when they
 * were. `isVaultSynced` is whether a vault of the phone is known to be synced. `subscription` is undefined while it
 * is not known, and `isSubscriptionConfirmed` is whether the last read brought it.
 */
export interface ProblemSources {
  readonly syncProblem: string
  readonly isVaultSynced: boolean
  readonly identity: PhoneIdentity | null | undefined
  readonly subscription: Subscription | null | undefined
  readonly isSubscriptionConfirmed: boolean
  readonly health: readonly HealthLine[]
  readonly clearedHealth?: readonly string[]
}

/** The key of the health item that says the subscription ended, will end, or is missing. */
export const SUBSCRIPTION_NEEDED = 'subscription-needed'
/** The key of the health item that says a round of sync over a vault failed. */
const SYNC_FAILED = 'sync-failed'
/** The keys of the health items that say why no vault is synced or listed: the server is not reached or refuses the phone. */
export const SYNC_STOPPED: readonly string[] = [
  'server-unreachable',
  'update-required',
  'device-revoked',
  'sign-in-failed',
  'rate-limited',
  'key-store-failed',
  'account-deleted',
]

export function getProblems(sources: ProblemSources): readonly Problem[] {
  const subscription = getSubscriptionProblems(sources.subscription)
  const isSubscriptionTold =
    subscription.length > 0 || (Boolean(sources.subscription) && sources.isSubscriptionConfirmed)
  const isSyncStopped = sources.health.some((line) => SYNC_STOPPED.includes(line.key))
  const syncProblems = isSyncStopped ? [] : getSyncProblems(sources.syncProblem)
  const health = sources.health.filter(
    (line) =>
      !(line.key === SUBSCRIPTION_NEEDED && isSubscriptionTold) &&
      !(line.key === SYNC_FAILED && (isSyncStopped || syncProblems.length > 0)),
  )
  return [
    ...subscription,
    ...syncProblems,
    ...getBackupProblems(sources),
    ...getHealthProblems(health),
  ].sort((a, b) => Number(a.tone === 'caution') - Number(b.tone === 'caution'))
}

function getSyncProblems(text: string): readonly Problem[] {
  if (!text) return []
  return [
    {
      id: 'sync/problem',
      title: t('problems.syncProblem'),
      detail: text,
      reason: t('problems.syncProblemReason'),
      tone: 'alarm',
      section: 'sync',
    },
  ]
}

function getBackupProblems({ identity, subscription, isVaultSynced }: ProblemSources): readonly Problem[] {
  if (!identity || identity.isBackedUp) return []
  if (!subscription && !isVaultSynced) return []
  return [
    {
      id: 'identity/backup',
      title: t('problems.backupTitle'),
      detail: t('problems.backupText'),
      tone: 'caution',
      section: 'account',
      page: 'words',
    },
  ]
}

function getSubscriptionProblems(subscription: Subscription | null | undefined): readonly Problem[] {
  const place = { tone: 'alarm', section: 'subscription' } as const
  const payment = {
    id: 'subscription/payment',
    title: t('problems.paymentFailed'),
    reason: t('problems.paymentFailedReason'),
    ...place,
  }
  if (subscription?.state === 'paymentFailed') {
    return [{ ...payment, detail: t('problems.paymentFailedText', { date: formatSubscriptionDate(subscription.date) }) }]
  }
  if (subscription?.state === 'onHold') {
    return [{ ...payment, detail: t('problems.onHoldText') }]
  }
  if (subscription?.state === 'expired') {
    return [
      {
        id: 'subscription/ended',
        title: t('problems.subscriptionEnded'),
        detail: t('problems.subscriptionEndedText', { date: formatSubscriptionDate(subscription.date) }),
        reason: t('problems.subscriptionEndedReason'),
        ...place,
      },
    ]
  }
  return []
}

function getHealthProblems(lines: readonly HealthLine[]): readonly Problem[] {
  return lines
    .filter((line, index) => lines.findIndex((one) => one.text === line.text) === index)
    .map((line) => ({
      id: line.id,
      title: line.text,
      detail: '',
      tone: line.severity === 'error' ? 'alarm' : 'caution',
      ...(line.key === SUBSCRIPTION_NEEDED ? { section: 'subscription' as const } : {}),
    }))
}
