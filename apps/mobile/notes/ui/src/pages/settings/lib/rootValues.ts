/** The value at the end of each row on the first page of the settings: what the section holds now. */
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
  readonly vaultCount: number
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
 * The value of each section that has one, empty while it is not known. The value of the account is the first and the
 * last group of its fingerprint, such as "K7Q2 … 9XMD", and empty without an identity.
 */
export function getRootValues(state: RootState): Readonly<Partial<Record<string, string>>> {
  return {
    account: state.identity ? shortenFingerprint(state.identity.accountFingerprint) : '',
    subscription: getValue(state.plan, t('settings.subscription.noPlan'), (one) => one.name),
    vaults: state.vaultCount === 0 ? '' : String(state.vaultCount),
    appearance: state.themeName,
    dictation: state.languageName,
    sync: getValue(state.syncLabel, t('settings.sync.off'), (label) => label),
    search: getValue(state.isSearchOn, '', (isOn) =>
      isOn ? t('settings.search.on') : t('settings.search.off'),
    ),
  }
}

function getValue<T>(
  value: T | null | undefined,
  missing: string,
  getText: (value: T) => string,
): string {
  if (value === undefined) return ''
  return value === null ? missing : getText(value)
}
