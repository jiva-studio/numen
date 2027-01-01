/**
 * The plans to buy in Google Play, a purchase and a restore, over the real clients: only the core and Google Play are in
 * memory.
 */
import { afterEach, describe, expect, it } from 'vitest'
import { flushPromises } from '@vue/test-utils'
import { effectScope, nextTick, shallowRef } from 'vue'
import { asValue } from '@numen/result'
import { reportFailure, runInBackground } from '@numen/ui'
import { createManualTimer } from '@/shared/testing/manualTimer'
import { PLANS } from '@/testing/settings/phone'
import { NO_NETWORK } from '@/testing/settings/phoneCore'
import {
  acceptPurchases,
  answerRestores,
  createPlayApi,
  createPurchasePhone,
  createReport,
  failReports,
  failReportsWith,
  listReports,
  listRestores,
  MAX_ON_WEBSITE,
  PAID,
  PAID_BEFORE,
  PLUS_IN_PLAY,
  PURCHASER,
} from '@/testing/settings/purchasePhone'
import { useStorePurchase, type StorePurchaseState } from './useStorePurchase'

const PLAY_FAILURES = ['noConnection', 'billingUnavailable', 'notOffered', 'failed'] as const
const SERVER_FAILED = { reason: 'serverFailed', message: NO_NETWORK.message }

const scopes: ReturnType<typeof effectScope>[] = []

async function startPurchases(...setup: Parameters<typeof createPurchasePhone>) {
  const phone = await createPurchasePhone(...setup)
  const account = shallowRef<string | undefined>('invented-account')
  const manual = createManualTimer()
  const scope = effectScope()
  scopes.push(scope)
  const purchase = scope.run(() =>
    useStorePurchase({
      purchases: phone.purchases,
      subscription: phone.subscription,
      timer: manual.timer,
      getAccount: () => account.value,
      reloadIdentity: async () => undefined,
    }),
  )
  if (purchase === undefined) throw new Error('the scope ran nothing')
  return { ...phone, account, scope, purchase, manual }
}

async function loadPlans(...setup: Parameters<typeof startPurchases>) {
  const phone = await startPurchases(...setup)
  await phone.purchase.loadOffers()
  return phone
}

type Phone = Awaited<ReturnType<typeof loadPlans>>

function purchasePlus(purchase: StorePurchaseState): Promise<void> {
  const plus = purchase.offers.value?.find((one) => one.id === 'plus-month')
  if (plus === undefined) throw new Error('Plus is not offered')
  return purchase.start(plus)
}

const listPlanIds = ({ offers }: StorePurchaseState): string[] | undefined =>
  offers.value?.map((one) => one.id)

function expectPlansOffered({ purchase }: Phone): void {
  expect(listPlanIds(purchase)).toHaveLength(8)
  expect(purchase.notice.value).toBeUndefined()
  expect(purchase.isPaidForOtherIdentity.value).toBe(false)
}

function expectMoveOffered({ purchase }: Phone): void {
  expect(purchase.isPaidForOtherIdentity.value).toBe(true)
  expect(purchase.notice.value).toBeUndefined()
}

/** Both ways a person leaves the purchase of an identity. */
const LEAVE = [
  ['its scope stops', ({ scope }: Phone) => scope.stop()],
  [
    'the phone has another identity',
    ({ account }: Phone) => {
      account.value = 'invented-other'
    },
  ],
] as const

afterEach(() => {
  for (const scope of scopes.splice(0)) scope.stop()
})

describe('the offers', () => {
  it.each([
    ['offers', 'holdOffers'],
    ['purchases of the Google account', 'holdPurchases'],
  ] as const)('are not known until the %s are read', async (_answer, holdAnswer) => {
    const phone = await startPurchases()
    const answer = phone.store[holdAnswer]()
    const loading = phone.purchase.loadOffers()
    await flushPromises()
    expect(phone.purchase.offers.value).toBeUndefined()
    expect(phone.purchase.notice.value).toBeUndefined()

    answer()
    await loading

    expectPlansOffered(phone)
  })

  it.each(PLAY_FAILURES)('have the reason of Google Play when it fails with %s', async (failure) => {
    const { purchase } = await loadPlans({}, { failure })

    expect(purchase.notice.value).toStrictEqual({ reason: failure })
    expect(listPlanIds(purchase)).toStrictEqual([])
  })

  it('have the reason of Google Play when only the purchases cannot be read', async () => {
    const { store, purchase } = await startPurchases()
    store.state.purchasesFailure = 'noConnection'

    await purchase.loadOffers()

    expect(purchase.notice.value).toStrictEqual({ reason: 'noConnection' })
  })

  it('have a reason when Google Play sells none of the plans', async () => {
    const { purchase } = await loadPlans({}, { offers: [] })

    expect(purchase.notice.value).toStrictEqual({ reason: 'notOffered' })
  })

  it('have the reason of the account server while its plans were not read, and are loaded once they are', async () => {
    const phone = await loadPlans({ plans: NO_NETWORK })
    expect(phone.purchase.notice.value).toStrictEqual(SERVER_FAILED)
    expect(phone.store.countCalls('getOffers')).toBe(0)

    phone.core.state.plans = { plans: PLANS }
    await phone.purchase.loadOffers()

    expectPlansOffered(phone)
  })

  it('have a reason of their own when the account server has no plans', async () => {
    const { store, purchase } = await loadPlans({ plans: { plans: [] } })

    expect(purchase.notice.value).toStrictEqual({ reason: 'noServerPlans' })
    expect(store.countCalls('getOffers')).toBe(0)
  })

  it.each([
    ['offers', 'offersTimedOut', ({ store }: Phone) => store.holdOffers()],
    ['purchases', 'purchasesTimedOut', ({ store }: Phone) => store.holdPurchases()],
    [
      'plans of the account server',
      'plansTimedOut',
      ({ core }: Phone) => {
        core.state.plans = { plans: PLANS }
        const held = core.hold('ListPlans')
        return () => runInBackground(held.answer(), reportFailure)
      },
    ],
  ] as const)('have a reason when the %s do not come in time, until they come', async (what, reason, hold) => {
    const phone = await startPurchases(what.startsWith('plans') ? { plans: NO_NETWORK } : {})
    const answer = hold(phone)
    const loading = phone.purchase.loadOffers()
    await flushPromises()
    expect(phone.purchase.notice.value).toBeUndefined()

    phone.manual.fire()
    expect(phone.purchase.notice.value).toStrictEqual({ reason })

    answer()
    await loading
    expectPlansOffered(phone)
  })

  it('stay when a later load gets no answer in time', async () => {
    const phone = await loadPlans()
    const answer = phone.store.holdOffers()
    const loading = phone.purchase.loadOffers()
    await flushPromises()

    phone.manual.fire()

    expectPlansOffered(phone)
    answer()
    await loading
  })

  it('leave no timer once they are read, or when the scope stops before the answer', async () => {
    const { store, purchase, scope, manual } = await loadPlans()
    expect(manual.pending.size).toBe(0)
    const answer = store.holdOffers()
    const loading = purchase.loadOffers()
    await flushPromises()
    expect(manual.pending.size).toBe(1)

    scope.stop()

    expect(manual.pending.size).toBe(0)
    answer()
    await loading
  })

  it('have the reason of the last load, and none after a load that worked', async () => {
    const phone = await loadPlans({}, { failure: 'noConnection' })
    phone.store.state.failure = 'billingUnavailable'
    await phone.purchase.loadOffers()
    expect(phone.purchase.notice.value).toStrictEqual({ reason: 'billingUnavailable' })

    phone.store.state.failure = undefined
    await phone.purchase.loadOffers()

    expectPlansOffered(phone)
  })

  it('of the identity before are cleared for another one', async () => {
    const { account, purchase } = await loadPlans({}, { purchases: [PAID_BEFORE] })

    account.value = 'invented-other'
    await nextTick()

    expect(purchase.offers.value).toBeUndefined()
    expect(purchase.isPaidForOtherIdentity.value).toBe(false)
  })
})

describe('a purchase', () => {
  it('gives Google the purchaser id of the account server, and reports the paid purchase', async () => {
    const { core, store, purchase, subscription } = await loadPlans()

    await purchasePlus(purchase)

    expect(core.getRequests('PrepareStorePurchase')).toStrictEqual([
      { plan: 'plus-month', store: 'googlePlay' },
    ])
    expect(store.requests).toStrictEqual([
      { productId: 'plus', basePlanId: 'monthly', purchaserId: PURCHASER },
    ])
    expect(listReports(core)).toStrictEqual([createReport('invented-token-1')])
    expect(subscription.current.value?.planId).toBe('plus-month')
    expect(purchase.notice.value).toBeUndefined()
  })

  it('runs once at a time, and no offers are loaded while it runs', async () => {
    const { store, purchase } = await loadPlans()
    const endDialog = store.holdDialog()
    const bought = purchasePlus(purchase)
    await flushPromises()
    expect(purchase.isBusy.value).toBe(true)

    await purchasePlus(purchase)
    await purchase.loadOffers()
    expect(store.requests).toHaveLength(1)
    expect(store.countCalls('getOffers')).toBe(1)

    endDialog()
    await bought
    expect(purchase.isBusy.value).toBe(false)
  })

  it.each(LEAVE)('does not open Google when %s before', async (_way, leave) => {
    const phone = await loadPlans()
    const prepare = phone.core.hold('PrepareStorePurchase')
    const bought = purchasePlus(phone.purchase)
    await flushPromises()
    expect(phone.core.countCalls('PrepareStorePurchase')).toBe(1)

    leave(phone)
    await prepare.answer()
    await bought

    expect(phone.store.requests).toStrictEqual([])
  })

  it('closed in the dialog of Google has no notice, and another one can start', async () => {
    const phone = await loadPlans()
    phone.store.state.dialogEnd = 'closes'
    await purchasePlus(phone.purchase)
    expectPlansOffered(phone)
    expect(listReports(phone.core)).toStrictEqual([])

    phone.store.state.dialogEnd = 'pays'
    await purchasePlus(phone.purchase)

    expect(listReports(phone.core)).toHaveLength(1)
  })

  it('that waits for an approval has a notice and no report, until a later load', async () => {
    const phone = await startPurchases({}, {}, (play) => ({
      ...createPlayApi(play),
      purchase: async () => asValue({ result: 'pending' as const }),
    }))
    await phone.purchase.loadOffers()

    await purchasePlus(phone.purchase)

    expect(phone.purchase.notice.value).toStrictEqual({ reason: 'pending' })
    expect(listReports(phone.core)).toStrictEqual([])
    await phone.purchase.loadOffers()
    expectPlansOffered(phone)
  })

  it.each(PLAY_FAILURES)('has the reason of Google Play when a purchase fails with %s', async (failure) => {
    const { core, store, purchase } = await loadPlans()
    store.state.dialogEnd = failure

    await purchasePlus(purchase)

    expect(purchase.notice.value).toStrictEqual({ reason: failure })
    expect(listReports(core)).toStrictEqual([])
  })

  it('has the reason of Google Play when the purchases cannot be read, and is not prepared', async () => {
    const { core, store, purchase } = await loadPlans()
    store.state.purchasesFailure = 'noConnection'

    await purchasePlus(purchase)

    expect(purchase.notice.value).toStrictEqual({ reason: 'noConnection' })
    expect(core.countCalls('PrepareStorePurchase')).toBe(0)
  })

  it('has the text of Numen Account when its server does not prepare it, and Google does not open', async () => {
    const { core, store, purchase } = await loadPlans()
    core.state.storePurchase = { ...core.state.storePurchase, prepare: () => NO_NETWORK }

    await purchasePlus(purchase)

    expect(purchase.notice.value).toStrictEqual(SERVER_FAILED)
    expect(store.requests).toStrictEqual([])
  })

  it('has no notice when the server does not prepare it for an identity subscribed elsewhere', async () => {
    const { core, purchase, subscription } = await loadPlans()
    core.state.storePurchase = { ...core.state.storePurchase, prepare: () => NO_NETWORK }
    core.state.subscription = MAX_ON_WEBSITE

    await purchasePlus(purchase)

    expect(subscription.current.value?.planId).toBe('max-month')
    expect(purchase.notice.value).toBeUndefined()
  })

  it('reads the subscription another payment gave at the same moment', async () => {
    const { core, purchase, subscription } = await loadPlans()
    failReportsWith(core, 'alreadySubscribed', MAX_ON_WEBSITE)

    await purchasePlus(purchase)

    expect(listReports(core)).toHaveLength(1)
    expect(subscription.current.value?.planId).toBe('max-month')
    expect(purchase.notice.value).toBeUndefined()
  })

  it('is not made while a paid one was not reported: that one is reported in its place', async () => {
    const { core, store, purchase, subscription } = await loadPlans()
    store.pay('invented-paid')

    await purchasePlus(purchase)

    expect(listReports(core)).toStrictEqual([createReport('invented-paid')])
    expect(core.countCalls('PrepareStorePurchase')).toBe(0)
    expect(store.requests).toStrictEqual([])
    expect(subscription.current.value?.planId).toBe('plus-month')
  })

  it('is unconfirmed until a later load brings the answer of the account server', async () => {
    const { core, store, purchase, subscription } = await loadPlans()
    failReports(core)
    await purchasePlus(purchase)
    expect(purchase.notice.value).toStrictEqual({ reason: 'unconfirmed' })
    await purchase.loadOffers()
    expect(purchase.notice.value).toStrictEqual({ reason: 'unconfirmed' })

    acceptPurchases(core, store)
    await purchase.loadOffers()

    expect(listReports(core)).toStrictEqual(
      Array.from({ length: 3 }, () => createReport('invented-token-1')),
    )
    expect(subscription.current.value?.planId).toBe('plus-month')
    expect(purchase.notice.value).toBeUndefined()
  })
})

describe('a Google account that pays for another identity', () => {
  it.each([
    ['the plans are sold', undefined],
    ['Google Play sells no plan', []],
  ])('has the move offered when %s, until Google lists no purchase', async (_kind, offers) => {
    const phone = await loadPlans(
      {},
      { purchases: [PAID_BEFORE], ...(offers === undefined ? {} : { offers }) },
    )
    expectMoveOffered(phone)
    expect(listReports(phone.core)).toStrictEqual([])

    phone.store.state.purchases = []
    await phone.purchase.loadOffers()

    expect(phone.purchase.isPaidForOtherIdentity.value).toBe(false)
  })

  it('has the reason of Google Play when the offers fail', async () => {
    const { store, purchase } = await loadPlans({}, { purchases: [PAID_BEFORE] })
    store.state.failure = 'noConnection'

    await purchase.loadOffers()

    expect(purchase.notice.value).toStrictEqual({ reason: 'noConnection' })
    expect(purchase.isPaidForOtherIdentity.value).toBe(false)
  })

  it('buys nothing when it paid after the plans were loaded', async () => {
    const phone = await loadPlans()
    phone.store.state.purchases = [PAID_BEFORE]

    await purchasePlus(phone.purchase)

    expectMoveOffered(phone)
    expect(phone.core.countCalls('PrepareStorePurchase')).toBe(0)
    expect(listRestores(phone.core)).toStrictEqual([])
    expect(phone.store.requests).toStrictEqual([])
  })

  it('has the move offered while Google lists a purchase the server answered as not acknowledged', async () => {
    const phone = await loadPlans()
    failReportsWith(phone.core, 'otherIdentity')
    await purchasePlus(phone.purchase)
    expectMoveOffered(phone)

    await phone.purchase.loadOffers()

    expect(phone.store.state.purchases).toStrictEqual([
      { ...PAID, purchaseToken: 'invented-token-1' },
    ])
    expectMoveOffered(phone)
  })
})

describe('a restore', () => {
  it('runs once at a time, and again after it ended', async () => {
    const { core, purchase, subscription } = await loadPlans({}, { purchases: [PAID_BEFORE] })
    answerRestores(core, { 'invented-paid': 'ended' })
    const held = core.hold('RestoreStorePurchase')
    const restored = purchase.restore.start()
    await flushPromises()
    await purchase.restore.start()
    await held.answer()
    await restored
    expect(listRestores(core)).toHaveLength(1)
    expect(purchase.restore.notice.value).toStrictEqual({ reason: 'noSubscriptionFound' })

    answerRestores(core, { 'invented-paid': PLUS_IN_PLAY })
    await purchase.restore.start()

    expect(listRestores(core)).toHaveLength(2)
    expect(subscription.current.value?.planId).toBe('plus-month')
    expect(purchase.restore.notice.value).toBeUndefined()
  })

  it('does not start during a purchase', async () => {
    const { core, store, purchase } = await loadPlans()
    const endDialog = store.holdDialog()
    const bought = purchasePlus(purchase)
    await flushPromises()

    await purchase.restore.start()
    endDialog()
    await bought

    expect(listRestores(core)).toStrictEqual([])
    expect(purchase.restore.notice.value).toBeUndefined()
  })

  it('stops a purchase from starting while it runs', async () => {
    const { core, purchase } = await loadPlans({}, { purchases: [PAID] })
    const held = core.hold('RestoreStorePurchase')
    const restored = purchase.restore.start()
    await flushPromises()

    await purchasePlus(purchase)
    await held.answer()
    await restored

    expect(listReports(core)).toStrictEqual([])
    expect(core.countCalls('PrepareStorePurchase')).toBe(0)
    expect(purchase.restore.notice.value).toStrictEqual(SERVER_FAILED)
  })

  it('that moved nothing leaves the move offered, and its notice closes', async () => {
    const phone = await loadPlans({}, { purchases: [PAID_BEFORE] })
    await phone.purchase.restore.start()
    expect(phone.purchase.restore.notice.value).toStrictEqual(SERVER_FAILED)

    phone.purchase.restore.closeNotice()

    expect(phone.purchase.restore.notice.value).toBeUndefined()
    expectMoveOffered(phone)
  })

  it('removes the notice of the purchase before it', async () => {
    const phone = await loadPlans()
    phone.core.state.storePurchase = {
      ...phone.core.state.storePurchase,
      prepare: () => NO_NETWORK,
    }
    await purchasePlus(phone.purchase)
    expect(phone.purchase.notice.value).toStrictEqual(SERVER_FAILED)

    await phone.purchase.restore.start()

    expectPlansOffered(phone)
  })

  it.each(LEAVE)('tries no other purchase after %s', async (_way, leave) => {
    const purchases = [
      { ...PAID_BEFORE, purchasedAt: 2 },
      { ...PAID_BEFORE, purchaseToken: 'invented-second', purchasedAt: 1 },
    ]
    const phone = await loadPlans({}, { purchases })
    answerRestores(phone.core, { 'invented-paid': 'ended', 'invented-second': PLUS_IN_PLAY })
    const held = phone.core.hold('RestoreStorePurchase')
    const restored = phone.purchase.restore.start()
    await flushPromises()

    leave(phone)
    await held.answer()
    await restored

    expect(listRestores(phone.core)).toStrictEqual([createReport('invented-paid')])
    expect(phone.purchase.restore.notice.value).toBeUndefined()
  })
})
