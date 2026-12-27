/** When the purchases of Google Play are checked for one the account server has not confirmed. */
import { afterEach, describe, expect, it } from 'vitest'
import { flushPromises } from '@vue/test-utils'
import { effectScope, nextTick, shallowRef } from 'vue'
import { returnToApp } from '@/shared/testing/screen'
import {
  createPurchasePhone,
  createReport,
  listReports,
  listRestores,
  PAID,
  PAID_BEFORE,
} from '@/testing/settings/purchasePhone'
import type { StorePurchases } from '../api/storePurchases'
import { useUnfinishedPurchases } from './useUnfinishedPurchases'

const scopes: ReturnType<typeof effectScope>[] = []

async function startCheck(...[state, play]: Parameters<typeof createPurchasePhone>) {
  const phone = await createPurchasePhone(state, play)
  const scope = effectScope()
  scopes.push(scope)
  scope.run(() => useUnfinishedPurchases(() => phone.purchases))
  await flushPromises()
  return { ...phone, scope }
}

type Phone = Awaited<ReturnType<typeof startCheck>>

async function checkOnReturn(): Promise<void> {
  returnToApp()
  await flushPromises()
}

async function checkOnChange({ store }: Pick<Phone, 'store'>): Promise<void> {
  store.tellOfChange()
  await flushPromises()
}

afterEach(() => {
  for (const scope of scopes.splice(0)) scope.stop()
})

describe('the check of the purchases', () => {
  it('starts with the core, and listens to Google before it reads the purchases', async () => {
    const { core, store, purchases } = await createPurchasePhone({}, { purchases: [PAID] })
    const started = shallowRef<StorePurchases>()
    const scope = effectScope()
    scopes.push(scope)
    scope.run(() => useUnfinishedPurchases(() => started.value))
    expect(store.calls).toStrictEqual([])

    started.value = purchases
    await nextTick()
    await flushPromises()

    expect(store.calls).toStrictEqual(['addListener purchasesChanged', 'getPurchases'])
    expect(listReports(core)).toStrictEqual([createReport('invented-paid')])
  })

  it.each([
    ['on the return to the app', checkOnReturn],
    ['when Google sends a change', checkOnChange],
  ])('reports a purchase %s', async (_when, check) => {
    const phone = await startCheck()
    phone.store.pay('invented-paid')

    await check(phone)

    expect(listReports(phone.core)).toStrictEqual([createReport('invented-paid')])
  })

  it('reports a purchase once for a return and a change at the same moment', async () => {
    const { core, store } = await startCheck()
    const held = core.hold('ReportStorePurchase')
    store.pay('invented-paid')

    returnToApp()
    store.tellOfChange()
    await flushPromises()
    await checkOnChange({ store })
    await held.answer()

    expect(listReports(core)).toHaveLength(1)
  })

  it.each([
    ['none', []],
    ['one the server confirmed', [PAID_BEFORE]],
  ])('asks the account server nothing when there is %s', async (_kind, purchases) => {
    const phone = await startCheck({}, { purchases })
    const reads = phone.core.countCalls('GetSubscription')

    await checkOnReturn()
    await checkOnChange(phone)

    expect(phone.store.countCalls('getPurchases')).toBe(3)
    expect(phone.core.countCalls('GetSubscription')).toBe(reads)
    expect(listReports(phone.core)).toStrictEqual([])
    expect(listRestores(phone.core)).toStrictEqual([])
  })

  it('ends with its scope', async () => {
    const phone = await startCheck()
    phone.scope.stop()
    await flushPromises()

    await checkOnReturn()
    await checkOnChange(phone)

    expect(phone.store.countCalls('getPurchases')).toBe(1)
  })
})
