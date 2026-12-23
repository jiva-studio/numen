/** The last usage the phone read, kept in its storage for the identity it belongs to. */
import { computed, type Ref } from 'vue'
import type { Result } from '@numen/result'
import { createAccountRecordStore, type AccountRecordDevice } from '@/shared/model/accountRecord'
import type { Usage } from '../lib/usage'
import { hasReset, isUsageRecord, type UsageRecord } from '../lib/usageRecord'

/** What the last usage is kept with: the storage of the phone, its identity, read without a server, and its clock. */
export interface UsageDevice extends AccountRecordDevice {
  readonly getNow: () => number
}

/** The usage to show, undefined while none is known for the identity of the phone, and the ways it changes. */
interface UsageStore {
  readonly usage: Readonly<Ref<Usage | undefined>>
  /** Hides the usage, then shows the stored one if it belongs to the identity of the phone and has not reset. */
  load(): Promise<void>
  /** Hides a usage whose allowance has reset. */
  hideExpiredUsage(): void
  /**
   * Reads the account of the phone; undefined without an identity. Removes a usage of another account, and any usage of a
   * phone without an identity; an identity that cannot be read only hides it.
   */
  readAccount(): Promise<Result<string | undefined, string>>
  /** Shows the usage and stores it for the account. */
  save(accountFingerprint: string, usage: Usage): void
}

export function createUsageStore({ getNow, ...device }: UsageDevice): UsageStore {
  const store = createAccountRecordStore<UsageRecord>(device, {
    key: 'numen.usage',
    isRecord: isUsageRecord,
    isValid: ({ usage }) => !hasReset(usage, getNow()),
    isHiddenOnFailure: true,
  })

  return {
    usage: computed(() => store.record.value?.usage),
    load: store.load,
    hideExpiredUsage: () => {
      const usage = store.record.value?.usage
      if (usage && hasReset(usage, getNow())) store.hide()
    },
    readAccount: store.readAccount,
    save: (accountFingerprint, usage) => store.save({ accountFingerprint, usage }),
  }
}
