/** The last usage the phone read, kept in its storage for the identity it belongs to. */
import { computed, shallowRef, type Ref } from 'vue'
import type { Result } from '@numen/result'
import { reportFailure, runInBackground } from '@numen/ui'
import type { DevicePreferences } from '@/shared/api/devicePreferences'
import type { Usage } from '../lib/usage'
import { hasReset, parseUsageRecord, type UsageRecord } from '../lib/usageRecord'

const STORAGE_KEY = 'numen.usage'

/** What the last usage is kept with: the storage of the phone, its identity, read without a server, and its clock. */
export interface UsageDevice {
  readonly storage: DevicePreferences
  readonly identity: {
    getIdentity(): Promise<Result<{ readonly accountFingerprint: string } | undefined, string>>
  }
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
   * Reads the account of the phone; undefined without an identity or when it cannot be read. Removes a usage of another
   * account, and any usage of a phone without an identity; an identity that cannot be read only hides it.
   */
  readAccount(): Promise<string | undefined>
  /** Shows the usage and stores it for the account. */
  save(accountFingerprint: string, usage: Usage): void
}

export function createUsageStore({ storage, identity, getNow }: UsageDevice): UsageStore {
  const record = shallowRef<UsageRecord | undefined>()
  let loads = 0

  function write(text: string): void {
    runInBackground(Promise.resolve(storage.setItem(STORAGE_KEY, text)), reportFailure)
  }

  function remove(): void {
    record.value = undefined
    write('')
  }

  return {
    usage: computed(() => record.value?.usage),
    load: async () => {
      loads += 1
      const own = loads
      record.value = undefined
      const stored = parseUsageRecord(await storage.getItem(STORAGE_KEY))
      if (stored === undefined) return
      const current = await identity.getIdentity()
      if (own !== loads || !current.ok) return
      if (current.value?.accountFingerprint !== stored.accountFingerprint) remove()
      else if (!hasReset(stored.usage, getNow())) record.value = stored
    },
    hideExpiredUsage: () => {
      if (record.value && hasReset(record.value.usage, getNow())) record.value = undefined
    },
    readAccount: async () => {
      const current = await identity.getIdentity()
      if (!current.ok) {
        record.value = undefined
        return undefined
      }
      const account = current.value?.accountFingerprint
      if (account === undefined || (record.value && record.value.accountFingerprint !== account)) {
        remove()
      }
      return account
    },
    save: (accountFingerprint, usage) => {
      loads += 1
      record.value = { accountFingerprint, usage }
      write(JSON.stringify(record.value))
    },
  }
}
