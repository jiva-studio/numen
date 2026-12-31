/** Which purchases a restore tries, and why it moved nothing. */
import { describe, expect, it } from 'vitest'
import { ref } from 'vue'
import { flushPromises } from '@vue/test-utils'
import { asFailure, asValue } from '@numen/result'
import { NO_NETWORK } from '@/testing/settings/phoneCore'
import {
  answerRestores,
  createPlayApi,
  createPurchasePhone,
  createReport,
  listRestores,
  MAX_ON_WEBSITE,
  PAID_BEFORE,
  PLUS_IN_PLAY,
} from '@/testing/settings/purchasePhone'
import type { StoreApi } from '../api/store'
import { createPurchaseRestore } from './createPurchaseRestore'
import type { PurchaseNotice } from './purchaseNotice'

const createPurchases = (times: Readonly<Record<string, number>>) =>
  Object.entries(times).map(([purchaseToken, purchasedAt]) => ({
    ...PAID_BEFORE,
    purchaseToken,
    purchasedAt,
  }))

async function createRestore(purchases: readonly (typeof PAID_BEFORE)[]) {
  const phone = await createPurchasePhone({}, { purchases })
  const notice = ref<PurchaseNotice>()
  const restore = createPurchaseRestore(phone.purchases, phone.subscription, notice)
  return { ...phone, notice, restore }
}

/** Why there is nothing to move, the purchases of Google Play and the answers of the account server. */
const NOTHING_TO_MOVE: readonly [
  string,
  Readonly<Record<string, number>>,
  Readonly<Record<string, string>>,
][] = [
  ['Google lists no purchase', {}, {}],
  ['every purchase ended', { first: 2, second: 1 }, { first: 'ended', second: 'ended' }],
  ['the store does not know the purchase', { first: 1 }, { first: 'unknownPurchase' }],
]

const isDropped = (): boolean => false

describe('a restore', () => {
  it('tries the newest purchase first, passes ended and unknown ones, and stops at the first that moves', async () => {
    const { core, subscription, notice, restore } = await createRestore(
      createPurchases({ third: 2, first: 4, fourth: 1, second: 3 }),
    )
    answerRestores(core, {
      first: 'ended',
      second: 'unknownPurchase',
      third: PLUS_IN_PLAY,
      fourth: MAX_ON_WEBSITE,
    })

    await restore(isDropped)

    expect(listRestores(core)).toStrictEqual(['first', 'second', 'third'].map(createReport))
    expect(subscription.current.value?.planId).toBe('plus-month')
    expect(notice.value).toBeUndefined()
  })

  it.each(NOTHING_TO_MOVE)('finds no subscription when %s', async (_reason, times, answers) => {
    const { core, notice, restore } = await createRestore(createPurchases(times))
    answerRestores(core, answers)

    await restore(isDropped)

    expect(listRestores(core)).toHaveLength(Object.keys(times).length)
    expect(notice.value).toStrictEqual({ reason: 'noSubscriptionFound' })
  })

  it('has the text of Numen Account when its server is away, and tries no other purchase', async () => {
    const { core, notice, restore } = await createRestore(
      createPurchases({ first: 3, second: 2, third: 1 }),
    )
    answerRestores(core, { first: 'ended', second: NO_NETWORK, third: PLUS_IN_PLAY })

    await restore(isDropped)

    expect(listRestores(core)).toStrictEqual(['first', 'second'].map(createReport))
    expect(notice.value).toStrictEqual({ reason: 'serverFailed', message: NO_NETWORK.message })
  })

  it('has the reason of Google Play when it lists nothing, and asks the account server nothing', async () => {
    const { core, store, notice, restore } = await createRestore([PAID_BEFORE])
    store.state.failure = 'billingUnavailable'

    await restore(isDropped)

    expect(notice.value).toStrictEqual({ reason: 'billingUnavailable' })
    expect(listRestores(core)).toStrictEqual([])
  })

  it('reads the subscription the identity got elsewhere, and tries no other purchase', async () => {
    const { core, subscription, notice, restore } = await createRestore(
      createPurchases({ first: 2, second: 1 }),
    )
    answerRestores(core, { first: 'alreadySubscribed', second: PLUS_IN_PLAY })
    core.state.subscription = MAX_ON_WEBSITE

    await restore(isDropped)

    expect(listRestores(core)).toStrictEqual([createReport('first')])
    expect(subscription.current.value?.planId).toBe('max-month')
    expect(notice.value).toBeUndefined()
  })

  it('has the text of Numen Account when the subscription got elsewhere cannot be read', async () => {
    const { core, notice, restore } = await createRestore([PAID_BEFORE])
    answerRestores(core, { 'invented-paid': 'alreadySubscribed' })
    core.state.subscription = NO_NETWORK

    await restore(isDropped)

    expect(notice.value).toStrictEqual({ reason: 'serverFailed', message: NO_NETWORK.message })
  })

  it('tries no other purchase and has no notice once it is dropped', async () => {
    const { core, notice, restore } = await createRestore(createPurchases({ first: 2, second: 1 }))
    answerRestores(core, { first: 'ended', second: 'ended' })
    const held = core.hold('RestoreStorePurchase')
    let isLeft = false
    const restored = restore(() => isLeft)
    await flushPromises()

    isLeft = true
    await held.answer()
    await restored

    expect(listRestores(core)).toStrictEqual([createReport('first')])
    expect(notice.value).toBeUndefined()
  })
})

describe('a restore from a store that lists no purchase', () => {
  /** A phone whose store lists the purchase of its account only after a sync, which ends with `answer`. */
  async function createSyncedRestore(answer: Awaited<ReturnType<StoreApi['syncPurchases']>>) {
    let syncs = 0
    const phone = await createPurchasePhone({}, {}, (play) => ({
      ...createPlayApi(play),
      syncPurchases: async () => {
        syncs += 1
        if (answer.ok) play.state.purchases = [PAID_BEFORE]
        return answer
      },
    }))
    answerRestores(phone.core, { 'invented-paid': PLUS_IN_PLAY })
    const notice = ref<PurchaseNotice>()
    const restore = createPurchaseRestore(phone.purchases, phone.subscription, notice)
    return { ...phone, notice, restore, countSyncs: () => syncs }
  }

  it('syncs the purchases once and restores the one it lists then', async () => {
    const { core, notice, restore, countSyncs } = await createSyncedRestore(asValue(undefined))

    await restore(isDropped)
    await restore(isDropped)

    expect(countSyncs()).toBe(1)
    expect(listRestores(core)).toStrictEqual([
      createReport('invented-paid'),
      createReport('invented-paid'),
    ])
    expect(notice.value).toBeUndefined()
  })

  it('has the reason of the store when the sync fails', async () => {
    const failure = { reason: 'failed', message: 'StoreKitError.unknown' } as const
    const { core, notice, restore } = await createSyncedRestore(asFailure(failure))

    await restore(isDropped)

    expect(notice.value).toStrictEqual(failure)
    expect(listRestores(core)).toStrictEqual([])
  })

  it('syncs nothing once it is dropped', async () => {
    const { restore, countSyncs } = await createSyncedRestore(asValue(undefined))

    await restore(() => true)

    expect(countSyncs()).toBe(0)
  })
})
