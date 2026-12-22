import { describe, expect, it } from 'vitest'
import {
  formatSize,
  getOfferLine,
  getOfferName,
  getPlanLine,
  getPlanOffer,
  getPlanTitle,
  getSavingText,
  getShownOffers,
  getStartPeriod,
  getSubscriptionView,
  getUsagePercent,
  getUsageText,
  getEndedPlanLine,
  getValidity,
  type SubscriptionPhase,
} from './subscriptionView'

const GIB = 2 ** 30
const PLUS = {
  id: 'plus',
  name: 'Plus',
  quotaBytes: 100 * GIB,
  priceCents: 1000,
  currency: 'USD',
  period: 'month' as const,
}
const PLUS_YEARLY = { ...PLUS, id: 'plus-yearly', priceCents: 9600, period: 'year' as const }
const BASIC = {
  id: 'basic',
  name: 'Basic',
  quotaBytes: 10 * GIB,
  priceCents: 500,
  currency: 'USD',
  period: 'month' as const,
}
const BASIC_YEARLY = { ...BASIC, id: 'basic-yearly', priceCents: 4800, period: 'year' as const }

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

  it('shows exactly 1 GB as GB', () => {
    expect(formatSize(GIB)).toBe('1 GB')
  })

  it('shows a size below 0.05 GB as MB', () => {
    expect(formatSize(25 * 2 ** 20)).toBe('25 MB')
    expect(formatSize(1.5 * 2 ** 20)).toBe('1.5 MB')
  })

  it('shows a size from 0.05 GB as GB', () => {
    expect(formatSize(0.5 * GIB)).toBe('0.5 GB')
  })

  it('shows a size below 1 MB as KB', () => {
    expect(formatSize(512 * 2 ** 10)).toBe('512 KB')
  })

  it('shows a size that rounds up to 1024 KB as 1 MB', () => {
    expect(formatSize(2 ** 20 - 1)).toBe('1 MB')
  })
})

describe('getPlanTitle', () => {
  it('leaves out Numen in front of the name', () => {
    expect(getPlanTitle('Numen Pro')).toBe('Pro')
  })

  it('keeps a name that does not start with Numen', () => {
    expect(getPlanTitle('Pro')).toBe('Pro')
    expect(getPlanTitle('Pro by Numen Studio')).toBe('Pro by Numen Studio')
  })
})

describe('getPlanLine', () => {
  it('leaves out Numen in front of the name', () => {
    expect(getPlanLine({ ...PLUS, name: 'Numen Plus' })).toBe('Plus, $10 / month, billed monthly')
  })

  it('joins the name, the price for a month and how often a monthly plan is billed', () => {
    expect(getPlanLine(PLUS)).toBe('Plus, $10 / month, billed monthly')
  })

  it('spreads the price of a yearly plan over its months and says it is billed yearly', () => {
    expect(getPlanLine(PLUS_YEARLY)).toBe('Plus, $8 / month, billed yearly')
  })

  it('shows only the name of a plan with no price', () => {
    expect(getPlanLine({ ...PLUS, priceCents: 0 })).toBe('Plus')
  })
})

describe('getPlanOffer', () => {
  it('leaves out Numen in front of the name', () => {
    expect(getPlanOffer({ ...PLUS, name: 'Numen Plus' }).name).toBe('Plus')
  })

  it('has the price for a month and the price of the year of a yearly plan', () => {
    expect(getPlanOffer(BASIC_YEARLY)).toStrictEqual({
      id: 'basic-yearly',
      period: 'year',
      name: 'Basic',
      size: '10 GB',
      price: '$4',
      periodPrice: '$48',
    })
  })

  it('rounds the price of a year for a month to the cent', () => {
    expect(getPlanOffer({ ...BASIC_YEARLY, priceCents: 5000 }).price).toBe('$4.17')
  })
})

describe('getSavingText', () => {
  it('says what a year saves against twelve months, in whole percent', () => {
    expect(getSavingText([BASIC, BASIC_YEARLY, PLUS, PLUS_YEARLY])).toBe('Save 20%')
  })

  it('says up to the largest saving when the sizes save different shares', () => {
    expect(getSavingText([BASIC, { ...BASIC_YEARLY, priceCents: 5400 }, PLUS, PLUS_YEARLY])).toBe(
      'Save up to 20%',
    )
  })

  it('says nothing when a size is not sold by the year or a year saves nothing', () => {
    expect(getSavingText([BASIC, BASIC_YEARLY, PLUS])).toBe('')
    expect(getSavingText([BASIC, { ...BASIC_YEARLY, priceCents: 6000 }])).toBe('')
    expect(getSavingText([])).toBe('')
  })
})

const formatPrice = (cents: number, currency: string): string =>
  getPlanOffer({ ...PLUS, priceCents: cents, currency }).price

describe('the price of an offer', () => {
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
      text: 'Your vaults on all your devices, with the Numen agent and speech to text. Change the plan any time.',
      tone: 'neutral',
    })
  })

  it('has no badge for an active subscription, because the plan row names the plan', () => {
    expect(ready('active')).toStrictEqual({ badge: '', text: '', tone: 'positive' })
  })

  it('badges a failed payment and an ended subscription with how it ended', () => {
    expect(ready('grace')).toMatchObject({ badge: 'Payment failed', tone: 'warning' })
    expect(ready('readOnly')).toMatchObject({ badge: 'Read only', tone: 'warning' })
    expect(ready('deleted')).toMatchObject({ badge: 'Deleted', tone: 'warning' })
  })

  it('says until when changes sync after a failed payment, and when the cloud deletes the vaults of an ended one', () => {
    const dates = {
      periodEnd: '2026-12-10T12:00:00Z',
      writesEnd: '2026-12-17T12:00:00Z',
      deleteAt: '2027-02-08T12:00:00Z',
    }

    expect(getSubscriptionView({ status: 'ready', phase: 'grace', dates }).text).toBe(
      'The payment did not go through. Changes keep syncing until December 17, 2026; update the payment method to keep syncing.',
    )
    expect(getSubscriptionView({ status: 'ready', phase: 'readOnly', dates }).text).toBe(
      'Changes stay on this device. The cloud deletes your synced vaults on February 8, 2027.',
    )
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
      badge: '',
      text: 'Sync your vaults between your devices. Notes and files are encrypted on your devices before they leave them.',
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
      text: 'The account server is not available.',
      tone: 'warning',
    })
  })
})

describe('getValidity', () => {
  const DATES = { periodEnd: '2026-12-23T12:00:00Z', writesEnd: '', deleteAt: '' }
  const OWNER = { isKeyMember: false }

  it('says when the paid period renews', () => {
    expect(getValidity(DATES, OWNER)).toStrictEqual({
      label: 'Renews',
      date: 'December 23, 2026',
    })
  })

  it('says until when the owner of the license key pays the subscription', () => {
    expect(getValidity(DATES, { isKeyMember: true })).toStrictEqual({
      label: 'Active until',
      date: 'December 23, 2026',
    })
  })

  it('says when a canceled subscription ends and that nothing more is charged', () => {
    expect(getValidity(DATES, { isCanceled: true })).toStrictEqual({
      label: 'Ends',
      date: 'December 23, 2026. Nothing more is charged.',
    })
  })

  it('writes the month in full, then the day and the year', () => {
    expect(getValidity({ ...DATES, periodEnd: '2026-11-23T12:00:00Z' }, OWNER).date).toBe(
      'November 23, 2026',
    )
  })

  it('has no date for an empty or an unreadable end of the period', () => {
    expect(getValidity({ ...DATES, periodEnd: '' }, OWNER).date).toBe('')
    expect(getValidity({ ...DATES, periodEnd: 'soon' }, OWNER).date).toBe('')
  })
})

describe('getEndedPlanLine', () => {
  it('says the plan ended and on which day', () => {
    const dates = { periodEnd: '2026-12-10T12:00:00Z', writesEnd: '', deleteAt: '' }

    expect(getEndedPlanLine('Pro, $12 / month, billed yearly', dates)).toBe(
      'Pro, $12 / month, billed yearly — ended December 10, 2026',
    )
  })

  it('says only that the plan ended when the day is not known', () => {
    expect(getEndedPlanLine('Pro', { periodEnd: '', writesEnd: '', deleteAt: '' })).toBe(
      'Pro — ended',
    )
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

  it('shows a small use in MB against the quota in GB', () => {
    expect(getUsageText(25 * 2 ** 20, 10 * GIB)).toBe('25 MB of 10 GB')
  })

  it('shows the used space above the quota as it is', () => {
    expect(getUsageText(20 * GIB, 10 * GIB)).toBe('20 GB of 10 GB')
  })
})

describe('getOfferLine', () => {
  const PRO_OFFER = {
    id: 'pro',
    period: 'month' as const,
    name: 'Pro',
    size: '250 GB',
    price: '$15',
    periodPrice: '$15',
  }
  const PRO_YEARLY_OFFER = {
    id: 'pro-yearly',
    period: 'year' as const,
    name: 'Pro',
    size: '250 GB',
    price: '$12',
    periodPrice: '$144',
  }

  it('shows the name and the price for a month of a monthly plan', () => {
    expect(getOfferLine(PRO_OFFER)).toBe('Pro, $15 / month')
  })

  it('adds what a yearly plan charges for its year', () => {
    expect(getOfferLine(PRO_YEARLY_OFFER)).toBe('Pro, $12 / month, billed $144 yearly')
  })

  it('leaves out the price of a plan with no price', () => {
    expect(getOfferLine({ ...PRO_YEARLY_OFFER, price: '', periodPrice: '' })).toBe('Pro')
  })

  it('names the plan by its name and its period', () => {
    expect(getOfferName(PRO_OFFER)).toBe('Pro monthly')
    expect(getOfferName(PRO_YEARLY_OFFER)).toBe('Pro yearly')
  })
})

describe('getShownOffers', () => {
  const OFFERS = [BASIC, BASIC_YEARLY, PLUS, PLUS_YEARLY].map((plan) => getPlanOffer(plan))

  it('shows the plans of the period chosen when both periods are sold', () => {
    expect(getShownOffers(OFFERS, 'year').map((offer) => offer.id)).toStrictEqual([
      'basic-yearly',
      'plus-yearly',
    ])
  })

  it('shows every plan when one period only is sold', () => {
    const monthly = [getPlanOffer(BASIC), getPlanOffer(PLUS)]
    expect(getShownOffers(monthly, 'year')).toStrictEqual(monthly)
  })

  it('starts on the period of the current plan, or on a month', () => {
    expect(getStartPeriod(OFFERS, 'plus-yearly')).toBe('year')
    expect(getStartPeriod(OFFERS, 'plus')).toBe('month')
    expect(getStartPeriod(OFFERS, '')).toBe('month')
  })
})
