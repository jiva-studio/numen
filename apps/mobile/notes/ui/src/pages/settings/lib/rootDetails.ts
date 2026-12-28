/** The line under each section on the first page of the settings: what the section holds now. */
import type { PhoneIdentity } from '@/entities/identity'
import type { SubscriptionPlan } from '@/entities/subscription'
import { t } from '@/shared/lib/t'
import { shortenFingerprint } from './fingerprint'

/**
 * What the first page shows of each section. A value not known yet is undefined; a value that is known to be missing is
 * null: no identity, no plan, no sync of the open vault, no semantic search on the phone.
 */
export interface RootState {
  readonly identity: PhoneIdentity | null | undefined
  readonly plan: SubscriptionPlan | null | undefined
  readonly themeName: string
  readonly syncLabel: string | null | undefined
  readonly isSearchOn: boolean | null | undefined
  readonly languageName: string
}

/** The sync of the open vault for the first page, from the identity of the phone and what Numen Sync said last. */
export function getSyncState(
  identity: PhoneIdentity | null | undefined,
  isStatusKnown: boolean,
  label: string,
): string | null | undefined {
  if (!identity) return identity
  if (!isStatusKnown) return undefined
  return label === '' ? null : label
}

/**
 * The line of each section that has one of its own, empty while its value is not known; another section keeps the line
 * of sections.json. The account shows the first and the last group of the fingerprint, such as "K7Q2 … 9XMD".
 */
export function getRootDetails(state: RootState): Readonly<Record<string, string>> {
  const details: Record<string, string> = {
    account: getLine(state.identity, t('settings.identity.create'), (one) =>
      t('settings.identity.short', { code: shortenFingerprint(one.accountFingerprint) }),
    ),
    subscription: getLine(state.plan, t('settings.subscription.choosePlan'), (one) => one.name),
    appearance: t('settings.appearance.themeDetail', { name: state.themeName }),
    dictation: state.languageName,
  }
  if (state.syncLabel !== null) details['sync'] = state.syncLabel ?? ''
  if (state.isSearchOn !== null) details['search'] = getSearchLine(state.isSearchOn)
  return details
}

function getLine<T>(value: T | null | undefined, missing: string, getText: (value: T) => string): string {
  if (value === undefined) return ''
  return value === null ? missing : getText(value)
}

function getSearchLine(isOn: boolean | undefined): string {
  if (isOn === undefined) return ''
  return isOn ? t('settings.search.on') : t('settings.search.off')
}
