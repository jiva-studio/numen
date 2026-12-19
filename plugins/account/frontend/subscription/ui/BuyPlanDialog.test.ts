/** The plans to subscribe to: the period switch, the tile picked and the plan Subscribe sends. */
import { afterEach, describe, expect, it } from 'vitest'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { getPlanOffer, type PlanOffer } from '../lib/subscriptionView'
import BuyPlanDialog from './BuyPlanDialog.vue'

const GIB = 2 ** 30
const createOffers = (id: string, gigabytes: number, monthCents: number, yearCents: number) => {
  const plan = { quotaBytes: gigabytes * GIB, currency: 'USD' }
  return [
    getPlanOffer({ ...plan, id, priceCents: monthCents, period: 'month' }),
    getPlanOffer({ ...plan, id: `${id}-yearly`, priceCents: yearCents, period: 'year' }),
  ]
}

const OFFERS = [
  ...createOffers('basic', 10, 500, 4800),
  ...createOffers('plus', 100, 1000, 9600),
  ...createOffers('pro', 250, 1500, 14400),
]

const mounted: VueWrapper[] = []

afterEach(() => {
  mounted.splice(0).forEach((one) => one.unmount())
})

const open = (offers: readonly PlanOffer[] = OFFERS, extra: { currentId?: string } = {}) => {
  const wrapper = mount(BuyPlanDialog, {
    props: { offers, saving: 'Save 20%', ...extra },
    attachTo: document.body,
  })
  mounted.push(wrapper)
  return wrapper
}

const getDialog = (): HTMLElement => {
  const found = document.body.querySelector<HTMLElement>('[role="dialog"]')
  if (found === null) throw new Error('no dialog')
  return found
}

const getRadios = (group: string): HTMLButtonElement[] =>
  Array.from(
    getDialog().querySelectorAll<HTMLButtonElement>(
      `[role="radiogroup"][aria-label="${group}"] [role="radio"]`,
    ),
  )

const getTile = (size: string): HTMLButtonElement => {
  const found = getRadios('Storage').find((one) => one.getAttribute('aria-label') === size)
  if (found === undefined) throw new Error(`no tile ${size}`)
  return found
}

const getPeriod = (text: string): HTMLButtonElement => {
  const found = getRadios('Billing period').find((one) => one.textContent.trim().startsWith(text))
  if (found === undefined) throw new Error(`no period ${text}`)
  return found
}

const getButton = (name: string): HTMLButtonElement => {
  const found = Array.from(getDialog().querySelectorAll('button')).find(
    (one) => (one.getAttribute('aria-label') ?? one.textContent.trim()) === name,
  )
  if (found === undefined) throw new Error(`no button ${name}`)
  return found
}

const click = async (element: HTMLElement) => {
  element.click()
  await flushPromises()
}

describe('BuyPlanDialog', () => {
  it('is named Choose a plan and shows a tile for each size, 100 GB picked at the start', () => {
    open()

    expect(getDialog().querySelector('h2')?.textContent).toBe('Choose a plan')
    expect(getRadios('Storage').map((one) => one.getAttribute('aria-label'))).toStrictEqual([
      '10 GB',
      '100 GB',
      '250 GB',
    ])
    expect(getTile('100 GB').getAttribute('aria-checked')).toBe('true')
    expect(getTile('10 GB').getAttribute('aria-checked')).toBe('false')
    expect(getDialog().textContent).toContain('100 GB, $10 / month')
  })

  it('marks the 100 GB tile as recommended', () => {
    open()

    expect(getTile('100 GB').textContent).toContain('Recommended')
    expect(getTile('10 GB').textContent).not.toContain('Recommended')
  })

  it('shows the prices of a month on Monthly and the prices of a year on Yearly', async () => {
    open()

    expect(getPeriod('Monthly').getAttribute('aria-checked')).toBe('true')
    expect(getPeriod('Yearly').textContent).toContain('Save 20%')
    expect(getTile('10 GB').textContent).toContain('$5')
    expect(getTile('10 GB').textContent).toContain('billed monthly')

    await click(getPeriod('Yearly'))

    expect(getPeriod('Yearly').getAttribute('aria-checked')).toBe('true')
    expect(getPeriod('Monthly').getAttribute('aria-checked')).toBe('false')
    expect(getTile('10 GB').textContent).toContain('$4')
    expect(getTile('10 GB').textContent).toContain('billed $48 yearly')
    expect(getTile('250 GB').textContent).toContain('billed $144 yearly')
  })

  it('picks the tile pressed', async () => {
    open()

    await click(getTile('250 GB'))

    expect(getTile('250 GB').getAttribute('aria-checked')).toBe('true')
    expect(getTile('100 GB').getAttribute('aria-checked')).toBe('false')
    expect(getDialog().textContent).toContain('250 GB, $15 / month')
  })

  it('emits the picked plan of the chosen period on Subscribe', async () => {
    const wrapper = open()

    await click(getPeriod('Yearly'))
    await click(getTile('10 GB'))
    await click(getButton('Subscribe'))

    expect(wrapper.emitted('choose')).toStrictEqual([
      [OFFERS.find((one) => one.id === 'basic-yearly')],
    ])
  })

  it('emits the recommended plan on Subscribe when no tile was pressed', async () => {
    const wrapper = open()

    await click(getButton('Subscribe'))

    expect(wrapper.emitted('choose')).toStrictEqual([[OFFERS.find((one) => one.id === 'plus')]])
  })

  it('has no period switch when the plans are sold by the month only', () => {
    open(OFFERS.filter((one) => one.period === 'month'))

    expect(getRadios('Billing period')).toStrictEqual([])
    expect(getRadios('Storage')).toHaveLength(3)
  })

  it('emits cancel from the close button', async () => {
    const wrapper = open()

    await click(getButton('Close'))

    expect(wrapper.emitted('cancel')).toHaveLength(1)
    expect(wrapper.emitted('choose')).toBeUndefined()
  })
})

describe('BuyPlanDialog changing the plan', () => {
  const openChange = async () => {
    const wrapper = open(OFFERS, { currentId: 'pro-yearly' })
    await wrapper.setProps({ pick: { period: 'year', size: '' } })
    return wrapper
  }

  it('marks the tile of the current plan and disables it', async () => {
    const wrapper = await openChange()
    await flushPromises()

    expect(getTile('250 GB').disabled).toBe(true)
    expect(getTile('250 GB').textContent).toContain('Current plan')
    await click(getTile('250 GB'))
    expect(getButton('Change plan').disabled).toBe(true)
    expect(wrapper.emitted('choose')).toBeUndefined()
  })

  it('marks no tile as recommended', async () => {
    await openChange()
    await flushPromises()

    expect(getDialog().textContent).not.toContain('Recommended')
  })

  it('starts on the period of the current plan with nothing picked', async () => {
    await openChange()
    await flushPromises()

    expect(getPeriod('Yearly').getAttribute('aria-checked')).toBe('true')
    expect(
      getRadios('Storage').filter((one) => one.getAttribute('aria-checked') === 'true'),
    ).toStrictEqual([])
    expect(getButton('Change plan').disabled).toBe(true)
  })

  it('emits the plan picked on Change plan', async () => {
    const wrapper = await openChange()
    await flushPromises()

    await click(getTile('100 GB'))
    await click(getButton('Change plan'))

    expect(wrapper.emitted('choose')?.[0]?.[0]).toMatchObject({ id: 'plus-yearly' })
  })

  it('offers the current size on the other period', async () => {
    const wrapper = await openChange()
    await flushPromises()

    await click(getPeriod('Monthly'))
    await click(getTile('250 GB'))
    await click(getButton('Change plan'))

    expect(wrapper.emitted('choose')?.[0]?.[0]).toMatchObject({ id: 'pro' })
  })
})
