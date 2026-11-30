import { describe, expect, it } from 'vitest'
import { applyAnswer, createAccount } from './subscriptionAccount'

describe('subscriptionAccount', () => {
  it('starts in loading state with empty fields and no plans', () => {
    const account = createAccount()

    expect(account.status.value).toBe('loading')
    expect(account.phase.value).toBe('')
    expect(account.plan.value).toBe('')
    expect(account.quotaBytes.value).toBe(0)
    expect(account.usedBytes.value).toBe(0)
    expect(account.marks.value).toStrictEqual({ isTrial: false, isLinkedByKey: false })
    expect(account.plans.value).toStrictEqual([])
  })

  it('clears phase, plan, dates, usage and trial when the answer has no identity', () => {
    const account = createAccount()
    account.status.value = 'ready'
    account.phase.value = 'active'
    account.plan.value = 'plus'
    account.quotaBytes.value = 100
    account.usedBytes.value = 50
    account.marks.value = { isTrial: true, isLinkedByKey: true }

    applyAnswer(account, {
      hasIdentity: false,
      phase: 'active',
      periodEndAt: '2026-12-23T12:00:00Z',
      writesEndAt: '2026-12-30T12:00:00Z',
      deleteAt: '2027-01-30T12:00:00Z',
      plan: 'plus',
      quotaBytes: 100,
      usedBytes: 50,
      isTrial: true,
    })

    expect(account.status.value).toBe('noIdentity')
    expect(account.phase.value).toBe('')
    expect(account.plan.value).toBe('')
    expect(account.dates.value).toStrictEqual({ periodEnd: '', writesEnd: '', deleteAt: '' })
    expect(account.quotaBytes.value).toBe(0)
    expect(account.usedBytes.value).toBe(0)
    expect(account.marks.value).toStrictEqual({ isTrial: false, isLinkedByKey: false })
  })
})
