/** The calls to the account server about the purchases in Google Play, and what is read after its answer. */
import { describe, expect, it, vi } from 'vitest'
import { flushPromises } from '@vue/test-utils'
import { asFailure, asValue } from '@numen/result'
import { NO_NETWORK, type PhoneCore } from '@/testing/settings/phoneCore'
import type { PlayStore } from '@/testing/settings/playStore'
import {
  acceptPurchases,
  answerRestores,
  createPlayApi,
  createPurchasePhone,
  createReference,
  createReport,
  failReports,
  failReportsWith,
  listReports,
  listRestores,
  PAID,
  PAID_BEFORE,
  PLUS_IN_PLAY,
} from '@/testing/settings/purchasePhone'
import type { StoreApi } from './store'

const addId = (purchase: typeof PAID) => ({ ...purchase, purchaseId: purchase.purchaseToken })

const failUnknownPurchase = (core: PhoneCore): void => failReportsWith(core, 'unknownPurchase')

describe('the report of a paid purchase', () => {
  it('has the store and the token, and the subscription and the usage are read after it', async () => {
    const { core, purchases, subscription } = await createPurchasePhone()

    expect(await purchases.report(createReference('invented-paid'))).toStrictEqual(asValue(undefined))

    expect(listReports(core)).toStrictEqual([createReport('invented-paid')])
    expect(subscription.current.value?.planId).toBe('plus-month')
    expect(core.countCalls('GetUsage')).toBe(1)
  })

  it('is sent once while it waits for its answer, and again after it failed', async () => {
    const { core, purchases } = await createPurchasePhone()
    failReports(core)
    const held = core.hold('ReportStorePurchase')
    const reports = [purchases.report(createReference('invented-paid')), purchases.report(createReference('invented-paid'))]
    await flushPromises()
    await held.answer()

    const failure = asFailure(NO_NETWORK.message)
    expect(await Promise.all(reports)).toStrictEqual([failure, failure])
    expect(listReports(core)).toHaveLength(1)

    await purchases.report(createReference('invented-paid'))
    expect(listReports(core)).toHaveLength(2)
  })

  it.each([
    ['did not answer', failReports],
    ['does not know the purchase yet', failUnknownPurchase],
  ])(
    'leaves the purchase unconfirmed while the account server %s',
    async (_answer, answerReports) => {
      const { core, store, purchases } = await createPurchasePhone()
      answerReports(core)
      await purchases.report(createReference('invented-paid'))
      expect(purchases.isUnconfirmed.value).toBe(true)

      acceptPurchases(core, store)
      await purchases.report(createReference('invented-paid'))

      expect(purchases.isUnconfirmed.value).toBe(false)
    },
  )
})

describe('a confirmed purchase', () => {
  it('calls its listeners until they stop, and a restored one does not', async () => {
    const { core, purchases } = await createPurchasePhone()
    answerRestores(core, { 'invented-paid': PLUS_IN_PLAY })
    const listener = vi.fn()
    const stop = purchases.watchConfirmed(listener)

    await purchases.restore(createReference('invented-paid'))
    expect(listener).not.toHaveBeenCalled()
    await purchases.report(createReference('invented-paid'))
    expect(listener).toHaveBeenCalledTimes(1)

    stop()
    await purchases.report(createReference('invented-paid'))
    expect(listener).toHaveBeenCalledTimes(1)
  })

  it('calls no listener when the subscription could not be read after it', async () => {
    const { core, purchases } = await createPurchasePhone({ subscription: PLUS_IN_PLAY })
    core.state.storePurchase = {
      ...core.state.storePurchase,
      report: () => {
        core.state.subscription = NO_NETWORK
        return { subscription: PLUS_IN_PLAY }
      },
    }
    const listener = vi.fn()
    purchases.watchConfirmed(listener)

    await purchases.report(createReference('invented-paid'))

    expect(listReports(core)).toHaveLength(1)
    expect(listener).not.toHaveBeenCalled()
  })
})

describe('the report of a change that starts later', () => {
  it('finishes the purchase and reads the subscription, and calls no listener', async () => {
    const { core, finished, purchases, subscription } = await createChangingTokenPhone()
    const listener = vi.fn()
    purchases.watchConfirmed(listener)

    await purchases.plans.reportChange(BOUGHT)

    expect(listReports(core)).toHaveLength(1)
    expect(finished).toStrictEqual(['invented-id'])
    expect(subscription.current.value?.planId).toBe('plus-month')
    expect(listener).not.toHaveBeenCalled()
  })

  it('without an answer leaves nothing unconfirmed: the store has made the change', async () => {
    const { core, finished, purchases } = await createChangingTokenPhone()
    failReports(core)

    await purchases.plans.reportChange(BOUGHT)

    expect(purchases.isUnconfirmed.value).toBe(false)
    expect(finished).toStrictEqual([])
  })
})

describe('the purchases Google lists', () => {
  it('are each reported while the account server has not confirmed them', async () => {
    const second = { ...PAID, purchaseToken: 'invented-second' }
    const { core, purchases } = await createPurchasePhone({}, { purchases: [PAID, second] })

    expect(await purchases.reportUnfinished()).toStrictEqual(asValue([PAID, second].map(addId)))

    expect(listReports(core)).toStrictEqual(
      ['invented-paid', 'invented-second'].map(createReport),
    )
  })

  it('are returned without the ones the account server says are over', async () => {
    const second = { ...PAID_BEFORE, purchaseToken: 'invented-second' }
    const { core, purchases } = await createPurchasePhone({}, { purchases: [PAID, second] })
    failReportsWith(core, 'ended')

    expect(await purchases.reportUnfinished()).toStrictEqual(asValue([second].map(addId)))
  })

  it('wait for the subscription while the report of an acknowledged one runs', async () => {
    const { core, store, purchases, subscription } = await createPurchasePhone()
    store.pay('invented-paid')
    const held = core.hold('GetSubscription')
    const report = purchases.report(createReference('invented-paid'))
    await flushPromises()
    expect(store.state.purchases).toStrictEqual([PAID_BEFORE])
    const planIds: (string | undefined)[] = []
    const listed = purchases
      .getPurchases()
      .then(() => planIds.push(subscription.current.value?.planId))
    await flushPromises()
    expect(planIds).toStrictEqual([])

    await held.answer()
    await Promise.all([report, listed])

    expect(planIds).toStrictEqual(['plus-month'])
  })
})

describe('the restore of a purchase', () => {
  it('has the store and the token, and the subscription and the usage are read after it', async () => {
    const { core, purchases, subscription } = await createPurchasePhone()
    answerRestores(core, { 'invented-paid': PLUS_IN_PLAY })

    expect(await purchases.restore(createReference('invented-paid'))).toStrictEqual(asValue(undefined))

    expect(listRestores(core)).toStrictEqual([createReport('invented-paid')])
    expect(subscription.current.value?.planId).toBe('plus-month')
    expect(core.countCalls('GetUsage')).toBe(1)
  })

  it('confirms a purchase whose report had no answer, also when the subscription cannot be read', async () => {
    const { core, purchases } = await createPurchasePhone()
    failReports(core)
    await purchases.report(createReference('invented-paid'))
    core.state.restorePurchase = () => {
      core.state.subscription = NO_NETWORK
      return { subscription: PLUS_IN_PLAY }
    }

    await purchases.restore(createReference('invented-paid'))

    expect(purchases.isUnconfirmed.value).toBe(false)
  })
})

async function createChangingTokenPhone() {
  const finished: string[] = []
  let reads = 0
  const createApi = (play: PlayStore): StoreApi => ({
    ...createPlayApi(play),
    name: 'appStore',
    getPurchases: async () => {
      reads += 1
      const purchase = {
        productId: 'numen_plus_monthly',
        purchaseId: 'invented-id',
        purchaseToken: `invented-read-${String(reads)}`,
        isAcknowledged: finished.includes('invented-id'),
        purchasedAt: 0,
      }
      return asValue([purchase])
    },
    finishPurchase: async (purchaseId) => {
      finished.push(purchaseId)
    },
  })
  return { ...(await createPurchasePhone({}, {}, createApi)), finished }
}

const BOUGHT = { purchaseId: 'invented-id', purchaseToken: 'invented-token' }

describe('a purchase whose token differs between two reads', () => {
  it('is sent with the name of its store and the token of the call', async () => {
    const { core, purchases } = await createChangingTokenPhone()

    await purchases.plans.prepare('plus-month')
    await purchases.report(BOUGHT)
    await purchases.restore(BOUGHT)

    const sent = { store: 'appStore', purchaseToken: 'invented-token' }
    expect(core.getRequests('PrepareStorePurchase')).toStrictEqual([
      { plan: 'plus-month', store: 'appStore' },
    ])
    expect(listReports(core)).toStrictEqual([sent])
    expect(listRestores(core)).toStrictEqual([sent])
  })

  it('is reported once while its report waits for the answer', async () => {
    const { core, purchases } = await createChangingTokenPhone()
    const held = core.hold('ReportStorePurchase')
    const reports = [purchases.report(BOUGHT), purchases.reportUnfinished()]
    await flushPromises()

    await held.answer()
    await Promise.all(reports)

    expect(listReports(core)).toHaveLength(1)
  })

  it('is listed after the report of it has read the subscription', async () => {
    const { core, finished, purchases, subscription } = await createChangingTokenPhone()
    finished.push('invented-id')
    const held = core.hold('GetSubscription')
    const report = purchases.report(BOUGHT)
    await flushPromises()
    const planIds: (string | undefined)[] = []
    const listed = purchases
      .getPurchases()
      .then(() => planIds.push(subscription.current.value?.planId))
    await flushPromises()
    expect(planIds).toStrictEqual([])

    await held.answer()
    await Promise.all([report, listed])

    expect(planIds).toStrictEqual(['plus-month'])
  })

  it('is confirmed by the store when the answer about it was lost', async () => {
    const { core, finished, purchases } = await createChangingTokenPhone()
    failReports(core)
    await purchases.report(BOUGHT)
    core.state.subscription = PLUS_IN_PLAY
    finished.push('invented-id')
    const listener = vi.fn()
    purchases.watchConfirmed(listener)

    await purchases.reportUnfinished()

    expect(purchases.isUnconfirmed.value).toBe(false)
    expect(listener).toHaveBeenCalledTimes(1)
    expect(listReports(core)).toHaveLength(1)
  })
})

describe('the end of a purchase in the store', () => {
  it('follows the answer that gave it to the identity', async () => {
    const { core, finished, purchases } = await createChangingTokenPhone()
    const held = core.hold('ReportStorePurchase')
    const report = purchases.report(BOUGHT)
    await flushPromises()
    expect(finished).toStrictEqual([])

    await held.answer()
    await report

    expect(finished).toStrictEqual(['invented-id'])
  })

  it.each(['alreadySubscribed', 'otherIdentity', 'ended'])(
    'follows the answer %s',
    async (error) => {
      const { core, finished, purchases } = await createChangingTokenPhone()
      failReportsWith(core, error)

      await purchases.report(BOUGHT)

      expect(finished).toStrictEqual(['invented-id'])
    },
  )

  it.each([
    ['does not know it', failUnknownPurchase],
    ['did not answer', failReports],
  ])('does not come while the account server %s', async (_answer, answerReports) => {
    const { core, finished, purchases } = await createChangingTokenPhone()
    answerReports(core)

    await purchases.report(BOUGHT)

    expect(finished).toStrictEqual([])
  })

  it('follows a restore that moved it', async () => {
    const { core, finished, purchases } = await createChangingTokenPhone()
    answerRestores(core, { 'invented-token': PLUS_IN_PLAY })

    await purchases.restore(BOUGHT)

    expect(finished).toStrictEqual(['invented-id'])
  })

  it.each([
    ['ended', 'ended'],
    ['gave no answer', NO_NETWORK],
  ])('does not follow a restore that %s', async (_end, answer) => {
    const { core, finished, purchases } = await createChangingTokenPhone()
    answerRestores(core, { 'invented-token': answer })

    await purchases.restore(BOUGHT)

    expect(finished).toStrictEqual([])
  })
})
