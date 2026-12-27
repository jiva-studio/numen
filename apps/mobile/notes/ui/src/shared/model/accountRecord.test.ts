/** A record kept for the identity of the phone, over a storage held in memory. */
import { describe, expect, it } from 'vitest'
import { asFailure, asValue, type Result } from '@numen/result'
import { createMemoryStorage } from '@/shared/testing/memoryStorage'
import { createAccountRecordStore } from './accountRecord'

const KEY = 'numen.test'
const GARDENER = '3F2A 91C0'
const BAKER = '5B8E 20D4'

interface TestRecord {
  readonly accountFingerprint: string
  readonly plan: string
}

const RECORD: TestRecord = { accountFingerprint: GARDENER, plan: 'plus' }

const isRecord = (value: unknown): value is TestRecord =>
  typeof value === 'object' && value !== null && 'plan' in value

type Identity = Result<{ readonly accountFingerprint: string } | undefined, string>

function createPhone(stored: string) {
  const storage = createMemoryStorage({ [KEY]: stored })
  const phone: { identity: Identity } = { identity: asValue({ accountFingerprint: GARDENER }) }
  const identity = { getIdentity: () => Promise.resolve(phone.identity) }
  const start = (options: { isHiddenOnFailure?: boolean } = {}) =>
    createAccountRecordStore<TestRecord>({ storage, identity }, { key: KEY, isRecord, ...options })
  return Object.assign(phone, { storage, start })
}

describe('a stored record', () => {
  it('is shown after a load for the identity it belongs to', async () => {
    const store = createPhone(JSON.stringify(RECORD)).start()

    await store.load()

    expect(store.record.value).toStrictEqual(RECORD)
    expect(store.hasNoIdentity.value).toBe(false)
  })

  it.each(['', 'half', 'null', '42', '[]', '{}', `{"accountFingerprint":"${GARDENER}"}`])(
    'is ignored when the storage holds %o in its place',
    async (unreadable) => {
      const store = createPhone(unreadable).start()

      await store.load()

      expect(store.record.value).toBeUndefined()
    },
  )

  it('is removed from the storage by a load for another identity', async () => {
    const phone = createPhone(JSON.stringify(RECORD))
    phone.identity = asValue({ accountFingerprint: BAKER })
    const store = phone.start()

    await store.load()

    expect(store.record.value).toBeUndefined()
    expect(phone.storage.items.get(KEY)).toBe('')
  })

  it('is not shown over a record saved while it was loaded', async () => {
    const saved = { ...RECORD, plan: 'max' }
    const store = createPhone(JSON.stringify(RECORD)).start()

    const loading = store.load()
    store.save(saved)
    await loading

    expect(store.record.value).toStrictEqual(saved)
  })
})

describe('a read of the account', () => {
  it('removes the record of a phone that has no identity', async () => {
    const phone = createPhone(JSON.stringify(RECORD))
    const store = phone.start()
    await store.load()
    phone.identity = asValue(undefined)

    expect(await store.readAccount()).toStrictEqual(asValue(undefined))

    expect(store.record.value).toBeUndefined()
    expect(store.hasNoIdentity.value).toBe(true)
    expect(phone.storage.items.get(KEY)).toBe('')
  })

  it.each([
    [false, RECORD],
    [true, undefined],
  ])('that fails with isHiddenOnFailure %s leaves the stored record', async (isHiddenOnFailure, shown) => {
    const phone = createPhone(JSON.stringify(RECORD))
    const store = phone.start({ isHiddenOnFailure })
    await store.load()
    phone.identity = asFailure('the core stopped')

    expect(await store.readAccount()).toStrictEqual(asFailure('the core stopped'))

    expect(store.record.value).toStrictEqual(shown)
    expect(phone.storage.items.get(KEY)).toBe(JSON.stringify(RECORD))
  })
})
