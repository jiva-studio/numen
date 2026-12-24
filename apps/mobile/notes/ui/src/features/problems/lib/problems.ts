/** The one list of what does not work on the phone, the worst first, each event once, also when two plugins report it. */
import type { PhoneIdentity } from '@/entities/identity'
import type { HealthLine } from '@/entities/plugin-health'
import type { Subscription } from '@/entities/subscription'
import { WORDS } from '../words'

/**
 * What does not work: its title, a quieter line with the reason and what to do, the section of the settings that
 * solves it, none when no page does, and the page under that section where the fix starts.
 */
export interface Problem {
  readonly id: string
  readonly title: string
  readonly detail: string
  readonly tone: 'alarm' | 'caution'
  readonly section?: 'account' | 'subscription' | 'sync'
  readonly page?: 'words'
}

/**
 * What the list is made of. `syncProblem` is why the identity or the synced vaults could not be read, empty when they
 * were. `subscription` is undefined while it is not known, and `isSubscriptionConfirmed` is whether the last read
 * brought it.
 */
export interface ProblemSources {
  readonly syncProblem: string
  readonly identity: PhoneIdentity | null | undefined
  readonly subscription: Subscription | null | undefined
  readonly isSubscriptionConfirmed: boolean
  readonly health: readonly HealthLine[]
}

/** The key of the health item that says the subscription ended, will end, or is missing. */
const SUBSCRIPTION_NEEDED = 'subscription-needed'
/** The key of the health item that says a round of sync over a vault failed. */
const SYNC_FAILED = 'sync-failed'
/** The keys of the health items that say why no vault is synced or listed: the server is not reached or refuses the phone. */
const SYNC_STOPPED: readonly string[] = [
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
  const health = sources.health.filter(
    (line) =>
      !(line.key === SUBSCRIPTION_NEEDED && isSubscriptionTold) &&
      !(line.key === SYNC_FAILED && isSyncStopped),
  )
  const isSyncTold = isSyncStopped || health.some((line) => line.key === SYNC_FAILED)
  return [
    ...subscription,
    ...(isSyncTold ? [] : getSyncProblems(sources.syncProblem)),
    ...getBackupProblems(sources.identity),
    ...getHealthProblems(health),
  ].sort((a, b) => Number(a.tone === 'caution') - Number(b.tone === 'caution'))
}

function getSyncProblems(text: string): readonly Problem[] {
  if (!text) return []
  return [{ id: 'sync/problem', title: WORDS.syncProblem, detail: text, tone: 'alarm', section: 'sync' }]
}

function getBackupProblems(identity: PhoneIdentity | null | undefined): readonly Problem[] {
  if (!identity || identity.isBackedUp) return []
  return [
    {
      id: 'identity/backup',
      title: WORDS.backupTitle,
      detail: WORDS.backupText,
      tone: 'caution',
      section: 'account',
      page: 'words',
    },
  ]
}

function getSubscriptionProblems(subscription: Subscription | null | undefined): readonly Problem[] {
  const place = { tone: 'alarm', section: 'subscription' } as const
  if (subscription?.state === 'paymentFailed') {
    const detail = WORDS.paymentFailedText(subscription.date)
    return [{ id: 'subscription/payment', title: WORDS.paymentFailed, detail, ...place }]
  }
  if (subscription?.state === 'onHold') {
    return [{ id: 'subscription/payment', title: WORDS.paymentFailed, detail: WORDS.onHoldText, ...place }]
  }
  if (subscription?.state === 'expired') {
    const detail = WORDS.subscriptionEndedText(subscription.date)
    return [{ id: 'subscription/ended', title: WORDS.subscriptionEnded, detail, ...place }]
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
