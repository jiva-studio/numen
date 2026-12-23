import { describe, expect, it } from 'vitest'
import { getManageAddress } from './googlePlay'

const SUBSCRIPTIONS = 'https://play.google.com/store/account/subscriptions'

describe('getManageAddress', () => {
  it('names the product and the app', () => {
    expect(getManageAddress(SUBSCRIPTIONS, 'plus')).toBe(
      'https://play.google.com/store/account/subscriptions?sku=plus&package=md.numen.notes',
    )
  })

  it('encodes the product', () => {
    const { searchParams } = new URL(getManageAddress(SUBSCRIPTIONS, 'plus&package=a b'))

    expect([...searchParams]).toEqual([
      ['sku', 'plus&package=a b'],
      ['package', 'md.numen.notes'],
    ])
  })

  it('is the page of all subscriptions when the product is not known', () => {
    expect(getManageAddress(SUBSCRIPTIONS, '')).toBe(SUBSCRIPTIONS)
  })
})
