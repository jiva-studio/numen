import { describe, expect, it } from 'vitest'
import type { Subscription } from '@/entities/subscription'
import { createWireIdentity } from '@/shared/testing/identityWire'
import { getAccountTile } from './accountTile'

const GB = 1024 ** 3

const PRO: Subscription = {
  planId: 'pro',
  date: '2027-03-12T00:00:00Z',
  usedBytes: 4.2 * GB,
  quotaBytes: 20 * GB,
  state: 'active',
  isCanceled: false,
  store: 'website',
}

const USED = { percent: 38, resetsAt: '2027-01-01T12:00:00Z' }
const identity = createWireIdentity()

describe('the tile of the account', () => {
  it('names the plan with the used allowance and storage', () => {
    expect(getAccountTile({ identity, subscription: PRO, planName: 'Pro', usage: USED })).toEqual({
      title: 'Numen Pro',
      detail: '38% used · 4.2 of 20 GB',
      isUsedUp: false,
      section: 'subscription',
    })
  })

  it('says until when the allowance is used up', () => {
    const tile = getAccountTile({
      identity,
      subscription: PRO,
      planName: 'Pro',
      usage: { ...USED, percent: 100 },
    })

    expect(tile.detail).toBe('100% until 1 January · 4.2 of 20 GB')
    expect(tile.isUsedUp).toBe(true)
  })

  it.each<[string, Subscription | null]>([
    ['without a subscription', null],
    ['with an expired one', { ...PRO, state: 'expired' }],
  ])('names the app alone and no storage for an identity %s', (_name, subscription) => {
    const tile = getAccountTile({ identity, subscription, planName: 'Pro', usage: USED })

    expect(tile).toMatchObject({ title: 'Numen', detail: '38% used' })
  })

  it('names no plan while the subscription is not known', () => {
    const tile = getAccountTile({ identity, subscription: undefined, planName: '', usage: undefined })

    expect(tile).toMatchObject({ title: 'Numen', detail: '' })
  })

  it('offers sync on a phone without an identity', () => {
    const tile = getAccountTile({
      identity: undefined,
      subscription: null,
      planName: '',
      usage: undefined,
    })

    expect(tile).toEqual({
      title: 'Turn on sync',
      detail: "Save your notes so you don't lose them",
      isUsedUp: false,
      section: 'account',
    })
  })
})
