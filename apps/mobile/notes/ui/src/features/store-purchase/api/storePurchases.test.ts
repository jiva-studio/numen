/** The calls to the account server about the purchases in Google Play, and what is read after its answer. */
import { describe, expect, it, vi } from 'vitest'
import { flushPromises } from '@vue/test-utils'
import { asFailure, asValue } from '@numen/result'
import { NO_NETWORK, type PhoneCore } from '@/testing/settings/phoneCore'
import {
  acceptPurchases,
  answerRestores,
  createPurchasePhone,
  createReport,
  failReports,
  failReportsWith,
  listReports,
  listRestores,
  PAID,
  PAID_BEFORE,
  PLUS_IN_PLAY,
} from '@/testing/settings/purchasePhone'

const failUnknownPurchase = (core: PhoneCore): void => failReportsWith(core, 'unknownPurchase')

describe('the report of a paid purchase', () => {
  it('has the store and the token, and the subscription and the usage are read after it', async () => {
    const { core, purchases, subscription } = await createPurchasePhone()

    expect(await purchases.report('invented-paid')).toStrictEqual(asValue(undefined))

    expect(listReports(core)).toStrictEqual([createReport('invented-paid')])
    expect(subscription.current.value?.planId).toBe('plus-month')
    expect(core.countCalls('GetUsage')).toBe(1)
  })

  it('is sent once while it waits for its answer, and again after it failed', async () => {
    const { core, purchases } = await createPurchasePhone()
    failReports(core)
    const held = core.hold('ReportStorePurchase')
    const reports = [purchases.report('invented-paid'), purchases.report('invented-paid')]
    await flushPromises()
    await held.answer()

    const failure = asFailure(NO_NETWORK.message)
    expect(await Promise.all(reports)).toStrictEqual([failure, failure])
    expect(listReports(core)).toHaveLength(1)

    await purchases.report('invented-paid')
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
      await purchases.report('invented-paid')
      expect(purchases.isUnconfirmed.value).toBe(true)

      acceptPurchases(core, store)
      await purchases.report('invented-paid')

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

    await purchases.restore('invented-paid')
    expect(listener).not.toHaveBeenCalled()
    await purchases.report('invented-paid')
    expect(listener).toHaveBeenCalledTimes(1)

    stop()
    await purchases.report('invented-paid')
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

    await purchases.report('invented-paid')

    expect(listReports(core)).toHaveLength(1)
    expect(listener).not.toHaveBeenCalled()
  })
})

describe('the purchases Google lists', () => {
  it('are each reported while the account server has not confirmed them', async () => {
    const second = { ...PAID, purchaseToken: 'invented-second' }
    const { core, purchases } = await createPurchasePhone({}, { purchases: [PAID, second] })

    expect(await purchases.reportUnfinished()).toStrictEqual(asValue([PAID, second]))

    expect(listReports(core)).toStrictEqual(
      ['invented-paid', 'invented-second'].map(createReport),
    )
  })

  it('are returned without the ones the account server says are over', async () => {
    const second = { ...PAID_BEFORE, purchaseToken: 'invented-second' }
    const { core, purchases } = await createPurchasePhone({}, { purchases: [PAID, second] })
    failReportsWith(core, 'ended')

    expect(await purchases.reportUnfinished()).toStrictEqual(asValue([second]))
  })

  it('wait for the subscription while the report of an acknowledged one runs', async () => {
    const { core, store, purchases, subscription } = await createPurchasePhone()
    store.pay('invented-paid')
    const held = core.hold('GetSubscription')
    const report = purchases.report('invented-paid')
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

    expect(await purchases.restore('invented-paid')).toStrictEqual(asValue(undefined))

    expect(listRestores(core)).toStrictEqual([createReport('invented-paid')])
    expect(subscription.current.value?.planId).toBe('plus-month')
    expect(core.countCalls('GetUsage')).toBe(1)
  })

  it('confirms a purchase whose report had no answer, also when the subscription cannot be read', async () => {
    const { core, purchases } = await createPurchasePhone()
    failReports(core)
    await purchases.report('invented-paid')
    core.state.restorePurchase = () => {
      core.state.subscription = NO_NETWORK
      return { subscription: PLUS_IN_PLAY }
    }

    await purchases.restore('invented-paid')

    expect(purchases.isUnconfirmed.value).toBe(false)
  })
})
