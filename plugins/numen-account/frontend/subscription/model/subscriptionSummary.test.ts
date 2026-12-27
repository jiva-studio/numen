import { describe, expect, it } from 'vitest'
import { ref } from 'vue'
import { createAccount } from './subscriptionAccount'
import { useSubscriptionSummary } from './subscriptionSummary'

const GIB = 2 ** 30

const LIGHT = {
  id: 'light',
  name: 'Light',
  quotaBytes: 100 * GIB,
  priceCents: 1000,
  currency: 'USD',
  period: 'month' as const,
}

describe('useSubscriptionSummary', () => {
  it('shows usage only when ready with a positive quota in active or grace phase', () => {
    const account = createAccount()
    const summary = useSubscriptionSummary(account, ref(''))
    account.quotaBytes.value = 10 * GIB
    account.usedBytes.value = 2 * GIB
    account.phase.value = 'active'

    expect(summary.usage.value).toBe('')
    expect(summary.isFull.value).toBe(false)

    account.status.value = 'ready'
    expect(summary.usage.value).toBe('2 GB of 10 GB')

    account.phase.value = 'grace'
    expect(summary.usage.value).toBe('2 GB of 10 GB')

    account.phase.value = 'readOnly'
    expect(summary.usage.value).toBe('')

    account.phase.value = ''
    expect(summary.usage.value).toBe('')

    account.phase.value = 'active'
    account.quotaBytes.value = 0
    expect(summary.usage.value).toBe('')
    expect(summary.isFull.value).toBe(false)
  })

  it('shows validity only when ready and active', () => {
    const account = createAccount()
    const summary = useSubscriptionSummary(account, ref(''))
    account.dates.value = { periodEnd: '2026-12-23T12:00:00Z', writesEnd: '', deleteAt: '' }
    account.phase.value = 'active'
    account.status.value = 'unreachable'

    expect(summary.validity.value).toBeUndefined()

    const expectedDate = new Intl.DateTimeFormat('en-US', { dateStyle: 'long' }).format(
      new Date('2026-12-23T12:00:00Z'),
    )
    account.status.value = 'ready'
    expect(summary.validity.value).toStrictEqual({
      label: 'Renews',
      date: expectedDate,
    })

    account.phase.value = 'grace'
    expect(summary.validity.value).toBeUndefined()
  })

  it.each([
    [10, false],
    [20, true],
    [30, true],
  ])('says for %i GB used of 20 GB whether the cloud is full: %s', (used, isFull) => {
    const account = createAccount()
    const summary = useSubscriptionSummary(account, ref(''))
    account.status.value = 'ready'
    account.phase.value = 'active'
    account.quotaBytes.value = 20 * GIB
    account.usedBytes.value = used * GIB

    expect(summary.usage.value).toBe(`${used} GB of 20 GB`)
    expect(summary.isFull.value).toBe(isFull)
  })

  it('says that a canceled subscription will not renew and when it ends', () => {
    const account = createAccount()
    const summary = useSubscriptionSummary(account, ref(''))
    account.status.value = 'ready'
    account.phase.value = 'active'
    account.dates.value = { periodEnd: '2026-12-23T12:00:00Z', writesEnd: '', deleteAt: '' }

    account.billing.value = { isCanceled: true }
    expect(summary.view.value.badge).toBe('Won’t renew')
    expect(summary.validity.value?.label).toBe('Ends')

    account.billing.value = {}
    expect(summary.view.value.badge).toBe('')
    expect(summary.validity.value?.label).toBe('Renews')
  })

  it('describes the plan the server lists, the size of a plan it does not list, and no plan', () => {
    const account = createAccount()
    const summary = useSubscriptionSummary(account, ref(''))
    account.plans.value = [LIGHT]
    account.quotaBytes.value = 50 * GIB

    expect(summary.planLine.value).toBe('')

    account.plan.value = 'light'
    expect(summary.planLine.value).toBe('Light, $10 / month, billed monthly')

    account.plan.value = 'gold'
    expect(summary.planLine.value).toBe('50 GB')
  })
})
