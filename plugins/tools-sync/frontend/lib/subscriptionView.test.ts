import { describe, expect, it } from 'vitest'
import {
  formatPrice,
  formatSize,
  getOfferDetail,
  getOfferLine,
  getPlanLine,
  getSubscriptionView,
  getUsagePercent,
  getUsageText,
  getValidity,
  type SubscriptionPhase,
} from './subscriptionView'

const GIB = 2 ** 30
const PLUS = { id: 'plus', name: 'Plus', quotaBytes: 100 * GIB, priceCents: 1500, currency: 'USD' }

describe('formatSize', () => {
  it('shows whole gibibytes as GB', () => {
    expect(formatSize(10 * GIB)).toBe('10 GB')
    expect(formatSize(250 * GIB)).toBe('250 GB')
  })

  it('shows one decimal for a part of a GB', () => {
    expect(formatSize(1.5 * GIB)).toBe('1.5 GB')
  })

  it('shows 0 GB for no bytes', () => {
    expect(formatSize(0)).toBe('0 GB')
  })
})

describe('getPlanLine', () => {
  it('joins the name, the size and the price for a month of a plan', () => {
    expect(getPlanLine(PLUS)).toBe('Plus, 100 GB, $15 / month')
  })

  it('leaves out an empty name and an empty price', () => {
    expect(getPlanLine({ ...PLUS, name: '' })).toBe('100 GB, $15 / month')
    expect(getPlanLine({ ...PLUS, priceCents: 0 })).toBe('Plus, 100 GB')
  })
})

describe('formatPrice', () => {
  it('has no price for no cents', () => {
    expect(formatPrice(0, 'USD')).toBe('')
  })

  it('shows whole dollars without cents and cents when there are some', () => {
    expect(formatPrice(500, 'USD')).toBe('$5')
    expect(formatPrice(499, 'USD')).toBe('$4.99')
  })

  it('shows the symbol of euro and the code of another currency', () => {
    expect(formatPrice(1000, 'EUR')).toBe('€10')
    expect(formatPrice(700, 'CHF')).toBe('7 CHF')
  })
})

describe('getSubscriptionView', () => {
  const DATES = { periodEnd: '2026-12-23T12:00:00Z', writesEnd: '', deleteAt: '' }
  const ready = (phase: SubscriptionPhase) =>
    getSubscriptionView({ status: 'ready', phase, dates: DATES })

  it('has no badge when there is no subscription, because the plans say it', () => {
    expect(ready('none')).toStrictEqual({
      badge: '',
      text: 'Sync your vaults between your devices. Pick the storage you need, change it any time.',
      tone: 'neutral',
    })
  })

  it('has no badge for an active subscription, because the plan row names the plan', () => {
    expect(ready('active')).toStrictEqual({ badge: '', text: '', tone: 'positive' })
  })

  it('badges an ended subscription with how it ended', () => {
    expect(ready('grace')).toMatchObject({ badge: 'Ended', tone: 'warning' })
    expect(ready('readOnly')).toMatchObject({ badge: 'Read only', tone: 'warning' })
    expect(ready('deleted')).toMatchObject({ badge: 'Deleted', tone: 'warning' })
  })

  it('shows a loading message before the first answer arrives', () => {
    expect(getSubscriptionView({ status: 'loading', phase: '', dates: DATES })).toStrictEqual({
      badge: '',
      text: 'Loading the subscription…',
      tone: 'neutral',
    })
  })

  it('shows an empty neutral view when ready without a phase', () => {
    expect(getSubscriptionView({ status: 'ready', phase: '', dates: DATES })).toStrictEqual({
      badge: '',
      text: '',
      tone: 'neutral',
    })
  })

  it('badges an identity without identity with the identity it needs', () => {
    const view = getSubscriptionView({ status: 'noIdentity', phase: '', dates: DATES })

    expect(view).toStrictEqual({
      badge: 'Needs an identity',
      text: 'Sync your vaults between your devices. Notes and files are encrypted on your devices before they leave them. Create an identity in the card above to start.',
      tone: 'neutral',
    })
  })

  it('says only that the server is not available, with no badge and no address', () => {
    const view = getSubscriptionView({
      status: 'unreachable',
      phase: '',
      dates: DATES,
      server: 'http://127.0.0.1:8787',
    })

    expect(view).toStrictEqual({
      badge: '',
      text: 'The sync server is not available.',
      tone: 'warning',
    })
  })
})

describe('getValidity', () => {
  const DATES = { periodEnd: '2026-12-23T12:00:00Z', writesEnd: '', deleteAt: '' }

  it('says when the paid period renews', () => {
    expect(getValidity(DATES, false)).toStrictEqual({
      label: 'Renews',
      date: 'December 23, 2026',
    })
  })

  it('says until when the trial lasts', () => {
    expect(getValidity(DATES, true).label).toBe('Trial until')
  })

  it('writes the month in full, then the day and the year', () => {
    expect(getValidity({ ...DATES, periodEnd: '2026-11-23T12:00:00Z' }, false).date).toBe(
      'November 23, 2026',
    )
  })

  it('has no date for an empty or an unreadable end of the period', () => {
    expect(getValidity({ ...DATES, periodEnd: '' }, false).date).toBe('')
    expect(getValidity({ ...DATES, periodEnd: 'soon' }, false).date).toBe('')
  })
})

describe('getUsagePercent', () => {
  it('is the share of the quota in whole percent', () => {
    expect(getUsagePercent(25 * GIB, 100 * GIB)).toBe(25)
  })

  it('stops at 100 when the space used is above the quota and is 0 without a quota', () => {
    expect(getUsagePercent(20 * GIB, 10 * GIB)).toBe(100)
    expect(getUsagePercent(GIB, 0)).toBe(0)
  })
})

describe('getUsageText', () => {
  it('says how much of the plan is used', () => {
    expect(getUsageText(2 * GIB, 100 * GIB)).toBe('2 GB of 100 GB')
  })

  it('shows the used space above the quota as it is', () => {
    expect(getUsageText(20 * GIB, 10 * GIB)).toBe('20 GB of 10 GB')
  })
})

describe('getOfferLine', () => {
  const PRO_OFFER = { id: 'pro', name: 'Pro', size: '250 GB', price: '$30' }

  it('names the plan with its size and its price for a month', () => {
    expect(getOfferLine(PRO_OFFER)).toBe('Pro, 250 GB, $30 / month')
    expect(getOfferDetail(PRO_OFFER)).toBe('250 GB, $30 / month')
  })

  it('leaves out the price of a plan with no price', () => {
    expect(getOfferLine({ ...PRO_OFFER, price: '' })).toBe('Pro, 250 GB')
  })

  it('leaves out an empty name or empty detail', () => {
    expect(getOfferLine({ ...PRO_OFFER, name: '' })).toBe('250 GB, $30 / month')
    expect(getOfferLine({ ...PRO_OFFER, size: '', price: '' })).toBe('Pro')
  })
})
