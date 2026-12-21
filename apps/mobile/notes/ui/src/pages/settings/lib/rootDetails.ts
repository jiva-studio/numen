/** The line under each section on the first page of the settings: what the section holds now. */
import type { PhoneIdentity } from '@/entities/identity'
import type { SubscriptionPlan } from '@/entities/subscription'
import { WORDS } from '../words'

/** What the first page shows of each section; a value unknown yet is undefined. */
export interface RootState {
  readonly identity: PhoneIdentity | undefined
  readonly plan: SubscriptionPlan | null
  readonly isSimpleTransition: boolean
  readonly syncLabel: string
  readonly isSearchOn: boolean | undefined
  readonly languageName: string
}

function shortenFingerprint(fingerprint: string): string {
  const groups = fingerprint.split(/\s+/).filter(Boolean)
  return groups.length > 2 ? `${groups[0] ?? ''} … ${groups.at(-1) ?? ''}` : fingerprint
}

/**
 * The line of each section that has one of its own; another section keeps the line of sections.json. The account shows
 * the first and the last group of the fingerprint, such as "K7Q2 … 9XMD".
 */
export function getRootDetails(state: RootState): Readonly<Record<string, string>> {
  const details: Record<string, string> = {
    account: state.identity
      ? WORDS.identityShort(shortenFingerprint(state.identity.accountFingerprint))
      : WORDS.createIdentity,
    subscription: state.plan ? WORDS.planName(state.plan.size, state.plan.isYearly) : WORDS.choosePlan,
    appearance: state.isSimpleTransition ? WORDS.simpleTransition : WORDS.standardTransition,
    dictation: state.languageName,
  }
  if (state.syncLabel) details['sync'] = state.syncLabel
  if (state.isSearchOn !== undefined) {
    details['search'] = state.isSearchOn ? WORDS.semanticSearchOn : WORDS.semanticSearchOff
  }
  return details
}
