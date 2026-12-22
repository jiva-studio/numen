/** The plans to subscribe to: the period switch, the tile picked and the plan Subscribe sends. */
import { afterEach, describe, expect, it } from 'vitest'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { getPlanOffer, type PlanOffer } from '../lib/subscriptionView'
import BuyPlanDialog from './BuyPlanDialog.vue'

const GIB = 2 ** 30
const createOffers = (
  title: string,
  gigabytes: number,
  monthCents: number,
  yearCents: number,
  usageMultiple?: number,
) => {
  const id = title.toLowerCase()
  const plan = {
    name: `Numen ${title}`,
    quotaBytes: gigabytes * GIB,
    currency: 'USD',
    ...(usageMultiple === undefined ? {} : { usageMultiple }),
  }
  return [
    getPlanOffer({ ...plan, id, priceCents: monthCents, period: 'month' }),
    getPlanOffer({ ...plan, id: `${id}-yearly`, priceCents: yearCents, period: 'year' }),
  ]
}

const OFFERS = [
  ...createOffers('Basic', 10, 500, 4800),
  ...createOffers('Light', 100, 1000, 9600),
  ...createOffers('Plus', 250, 1500, 14400).map((one) => ({ ...one, isRecommended: true })),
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

const getTile = (name: string): HTMLButtonElement => {
  const found = getRadios('Plan').find((one) => one.getAttribute('aria-label') === name)
  if (found === undefined) throw new Error(`no tile ${name}`)
  return found
}

const getTileLines = (name: string): string[] =>
  Array.from(getTile(name).querySelectorAll('li')).map((one) => one.textContent.trim())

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
  it('is named Choose a plan and shows a tile for each plan, the recommended one picked at the start', () => {
    open()

    expect(getDialog().querySelector('h2')?.textContent).toBe('Choose a plan')
    expect(getRadios('Plan').map((one) => one.getAttribute('aria-label'))).toStrictEqual([
      'Basic',
      'Light',
      'Plus',
    ])
    expect(getTile('Plus').getAttribute('aria-checked')).toBe('true')
    expect(getTile('Basic').getAttribute('aria-checked')).toBe('false')
    expect(getDialog().textContent).toContain('Plus, $15 / month')
  })

  it('marks the plan the server recommends', () => {
    open()

    expect(getTile('Plus').textContent).toContain('Recommended')
    expect(getTile('Basic').textContent).not.toContain('Recommended')
  })

  it('marks and picks no plan when the server recommends none', () => {
    open(createOffers('Plus', 20, 1200, 12000))

    expect(getDialog().textContent).not.toContain('Recommended')
    expect(getTile('Plus').getAttribute('aria-checked')).toBe('false')
    expect(getButton('Subscribe').disabled).toBe(true)
  })

  it('shows the usage the server tells for a plan and its storage on its tile', () => {
    open([...createOffers('Light', 2, 500, 4800, 1), ...createOffers('Plus', 20, 1200, 12000, 7)])

    expect(getTileLines('Light')).toStrictEqual(['1× usage', '2 GB of storage'])
    expect(getTileLines('Plus')).toStrictEqual(['7× more usage than Light', '20 GB of storage'])
  })

  it('shows only the storage of a plan whose usage the server does not tell', () => {
    open([...createOffers('Light', 2, 500, 4800, 0), ...createOffers('Plus', 20, 1200, 12000)])

    expect(getTileLines('Light')).toStrictEqual(['2 GB of storage'])
    expect(getTileLines('Plus')).toStrictEqual(['20 GB of storage'])
  })

  it('shows the prices of a month on Monthly and the prices of a year on Yearly', async () => {
    open()

    expect(getPeriod('Monthly').getAttribute('aria-checked')).toBe('true')
    expect(getPeriod('Yearly').textContent).toContain('Save 20%')
    expect(getTile('Basic').textContent).toContain('$5')
    expect(getTile('Basic').textContent).toContain('billed monthly')

    await click(getPeriod('Yearly'))

    expect(getPeriod('Yearly').getAttribute('aria-checked')).toBe('true')
    expect(getPeriod('Monthly').getAttribute('aria-checked')).toBe('false')
    expect(getTile('Basic').textContent).toContain('$4')
    expect(getTile('Basic').textContent).toContain('billed $48 yearly')
    expect(getTile('Plus').textContent).toContain('billed $144 yearly')
  })

  it('picks the tile pressed', async () => {
    open()

    await click(getTile('Light'))

    expect(getTile('Light').getAttribute('aria-checked')).toBe('true')
    expect(getTile('Plus').getAttribute('aria-checked')).toBe('false')
    expect(getDialog().textContent).toContain('Light, $10 / month')
  })

  it('emits the picked plan of the chosen period on Subscribe', async () => {
    const wrapper = open()

    await click(getPeriod('Yearly'))
    await click(getTile('Basic'))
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
    expect(getRadios('Plan')).toHaveLength(3)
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
    const wrapper = open(OFFERS, { currentId: 'plus-yearly' })
    await wrapper.setProps({ pick: { period: 'year', name: '' } })
    return wrapper
  }

  it('marks the tile of the current plan and disables it', async () => {
    const wrapper = await openChange()
    await flushPromises()

    expect(getTile('Plus').disabled).toBe(true)
    expect(getTile('Plus').textContent).toContain('Current plan')
    await click(getTile('Plus'))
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
      getRadios('Plan').filter((one) => one.getAttribute('aria-checked') === 'true'),
    ).toStrictEqual([])
    expect(getButton('Change plan').disabled).toBe(true)
  })

  it('emits the plan picked on Change plan', async () => {
    const wrapper = await openChange()
    await flushPromises()

    await click(getTile('Light'))
    await click(getButton('Change plan'))

    expect(wrapper.emitted('choose')?.[0]?.[0]).toMatchObject({ id: 'light-yearly' })
  })

  it('offers the current plan on the other period', async () => {
    const wrapper = await openChange()
    await flushPromises()

    await click(getPeriod('Monthly'))
    await click(getTile('Plus'))
    await click(getButton('Change plan'))

    expect(wrapper.emitted('choose')?.[0]?.[0]).toMatchObject({ id: 'plus' })
  })
})
