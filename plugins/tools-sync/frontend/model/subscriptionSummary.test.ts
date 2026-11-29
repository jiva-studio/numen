import { describe, expect, it } from 'vitest'
import { ref } from 'vue'
import { createAccount } from './subscriptionAccount'
import { useSubscriptionSummary } from './subscriptionSummary'

const GIB = 2 ** 30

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
})
