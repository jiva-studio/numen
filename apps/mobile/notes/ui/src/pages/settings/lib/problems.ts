/** Which problems the settings show: the worst first, and none the person dismissed while it stays the same. */
import type { PhoneIdentity } from '@/entities/identity'
import type { Subscription } from '@/entities/subscription'
import type { SettingsProblem } from './settings'
import { WORDS } from '../words'

/** What does not work: the sync of the phone, the backup of an identity whose words are not checked, the subscription. */
export function getProblems(
  syncProblem: string,
  identity: PhoneIdentity | undefined,
  subscription: Subscription | null,
): readonly SettingsProblem[] {
  return [...getSyncProblems(syncProblem), ...getBackupProblems(identity), ...getSubscriptionProblems(subscription)]
}

function getSyncProblems(text: string): readonly SettingsProblem[] {
  if (!text) return []
  return [{ id: 'sync/problem', title: WORDS.syncProblem, tone: 'alarm', section: 'sync', detail: text }]
}

function getBackupProblems(identity: PhoneIdentity | undefined): readonly SettingsProblem[] {
  if (!identity || identity.isBackedUp) return []
  return [
    {
      id: 'identity/backup',
      title: WORDS.backupTitle,
      tone: 'caution',
      section: 'account',
      detail: WORDS.backupText,
      page: 'words',
    },
  ]
}

function getSubscriptionProblems(subscription: Subscription | null): readonly SettingsProblem[] {
  if (subscription?.state === 'paymentFailed') {
    const detail = WORDS.paymentFailedText(subscription.date)
    return [{ id: 'subscription/payment', title: WORDS.paymentFailed, tone: 'alarm', section: 'subscription', detail }]
  }
  if (subscription?.state === 'onHold') {
    const detail = WORDS.onHoldText
    return [{ id: 'subscription/payment', title: WORDS.paymentFailed, tone: 'alarm', section: 'subscription', detail }]
  }
  if (subscription?.state === 'expired') {
    const detail = WORDS.readOnlyText(subscription.date)
    return [{ id: 'subscription/expired', title: WORDS.readOnly, tone: 'alarm', section: 'subscription', detail }]
  }
  return []
}

/** What a dismissal remembers of a problem: the problem is shown again when this changes. */
export function getProblemMark(problem: SettingsProblem): string {
  return `${problem.title}\n${problem.detail}`
}

/** The problems not dismissed, alarms before cautions. */
export function getShownProblems(
  problems: readonly SettingsProblem[],
  dismissed: Readonly<Record<string, string>>,
): readonly SettingsProblem[] {
  return [...problems]
    .filter((one) => dismissed[one.id] !== getProblemMark(one))
    .sort((a, b) => Number(a.tone === 'caution') - Number(b.tone === 'caution'))
}
