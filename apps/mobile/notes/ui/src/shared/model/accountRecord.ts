/** The last answer of a server the phone read, kept in its storage for the identity it belongs to. */
import { shallowRef, type Ref } from 'vue'
import { asValue, type Result } from '@numen/result'
import { reportFailure, runInBackground } from '@numen/ui'
import type { DevicePreferences } from '../api/devicePreferences'

/** A record and the identity it belongs to. */
interface AccountRecord {
  readonly accountFingerprint: string
}

/** What a record is kept with: the storage of the phone, and its identity, read without a server. */
export interface AccountRecordDevice {
  readonly storage: DevicePreferences
  readonly identity: {
    getIdentity(): Promise<Result<{ readonly accountFingerprint: string } | undefined, string>>
  }
}

/**
 * Where a record is stored, whether a stored value is one, whether it may still be shown when it is loaded, and whether it
 * is hidden while the identity cannot be read.
 */
interface AccountRecordOptions<T extends AccountRecord> {
  readonly key: string
  readonly isRecord: (value: unknown) => value is T
  readonly isValid?: (record: T) => boolean
  readonly isHiddenOnFailure?: boolean
}

/** The record to show, undefined while none is known for the identity of the phone, and the ways it changes. */
interface AccountRecordStore<T extends AccountRecord> {
  readonly record: Readonly<Ref<T | undefined>>
  /** Whether the last answer about the identity was that the phone has none. */
  readonly hasNoIdentity: Readonly<Ref<boolean>>
  /** Hides the record, then shows the stored one if it is valid and belongs to the identity of the phone. */
  readonly load: () => Promise<void>
  /** Hides the record and leaves the stored one. */
  hide(): void
  /**
   * Reads the account of the phone; undefined without an identity. Removes a record of another account, and any record
   * of a phone without an identity.
   */
  readonly readAccount: () => Promise<Result<string | undefined, string>>
  /** Shows the record and stores it. */
  save(record: T): void
}

function parseJson(text: string | null): unknown {
  try {
    return JSON.parse(text ?? '')
  } catch {
    // A text that is not JSON holds no record.
    return undefined
  }
}

export function createAccountRecordStore<T extends AccountRecord>(
  { storage, identity }: AccountRecordDevice,
  { key, isRecord, isValid = () => true, isHiddenOnFailure = false }: AccountRecordOptions<T>,
): AccountRecordStore<T> {
  const record = shallowRef<T | undefined>()
  const hasNoIdentity = shallowRef(false)
  let loads = 0
  let identityReads = 0

  function write(text: string): void {
    runInBackground(Promise.resolve(storage.setItem(key, text)), reportFailure)
  }

  function remove(): void {
    record.value = undefined
    write('')
  }

  async function readIdentity() {
    identityReads += 1
    const own = identityReads
    const found = await identity.getIdentity()
    if (found.ok && own === identityReads) hasNoIdentity.value = found.value === undefined
    return found
  }

  return {
    record,
    hasNoIdentity,
    load: async () => {
      loads += 1
      const own = loads
      record.value = undefined
      hasNoIdentity.value = false
      const stored = parseJson(await storage.getItem(key))
      const current = await readIdentity()
      if (own !== loads || !current.ok || !isRecord(stored)) return
      if (current.value?.accountFingerprint !== stored.accountFingerprint) remove()
      else if (isValid(stored)) record.value = stored
    },
    hide: () => {
      record.value = undefined
    },
    readAccount: async () => {
      const current = await readIdentity()
      if (!current.ok) {
        if (isHiddenOnFailure) record.value = undefined
        return current
      }
      const fingerprint = current.value?.accountFingerprint
      if (
        fingerprint === undefined ||
        (record.value && record.value.accountFingerprint !== fingerprint)
      )
        remove()
      return asValue(fingerprint)
    },
    save: (next) => {
      loads += 1
      record.value = next
      write(JSON.stringify(next))
    },
  }
}
