import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { asValue, ReportedError, type PluginContext } from '@numen/plugin-sdk'
import type { SubscriptionClient } from '../api/subscription'
import SubscriptionCard from './SubscriptionCard.vue'

type SubscriptionResponse = Awaited<ReturnType<SubscriptionClient['getSubscription']>>

const NOW = new Date('2026-11-23T12:00:00Z')
const CHECKOUT_URL = 'https://pay.example/checkout/abc'
const PORTAL_URL = 'https://portal.example/session/1'

const GIB = 2 ** 30
const createPlans = (id: string, gigabytes: number, monthCents: number, yearCents: number) => {
  const plan = { name: id, quotaBytes: gigabytes * GIB, currency: 'USD' }
  return [
    { ...plan, id, priceCents: monthCents, period: 'month' as const },
    { ...plan, id: `${id}-yearly`, priceCents: yearCents, period: 'year' as const },
  ]
}
const PLANS = [
  ...createPlans('basic', 10, 500, 4800),
  ...createPlans('plus', 100, 1000, 9600).map((plan) => ({ ...plan, isChargedNow: false })),
  ...createPlans('pro', 250, 1500, 14400).map((plan) => ({ ...plan, isChargedNow: true })),
]
const quotaOf = (plan: string): number => PLANS.find((one) => one.id === plan)?.quotaBytes ?? 0

const createResponse = (patch: Partial<SubscriptionResponse> = {}): SubscriptionResponse => ({
  hasIdentity: true,
  isSyncChosen: true,
  phase: 'none',
  periodEndAt: '',
  writesEndAt: '',
  deleteAt: '',
  plan: '',
  quotaBytes: 0,
  usedBytes: 0,
  ...patch,
})

const ACTIVE_ON_PLUS = createResponse({
  phase: 'active',
  role: 'owner',
  actions: ['changePlan', 'openBillingPortal'],
  periodEndAt: '2026-12-23T12:00:00Z',
  plan: 'plus',
  quotaBytes: 100 * GIB,
  usedBytes: 2 * GIB,
})

const createClient = (answer: () => Promise<SubscriptionResponse>) => ({
  getSubscription: vi.fn<SubscriptionClient['getSubscription']>(answer),
  listPlans: vi.fn<SubscriptionClient['listPlans']>(() => Promise.resolve(PLANS)),
  changePlan: vi.fn<SubscriptionClient['changePlan']>((plan) =>
    Promise.resolve(createResponse({ ...ACTIVE_ON_PLUS, plan, quotaBytes: quotaOf(plan) })),
  ),
  createCheckout: vi.fn<SubscriptionClient['createCheckout']>(() => Promise.resolve(CHECKOUT_URL)),
  linkSubscription: vi.fn<SubscriptionClient['linkSubscription']>(() =>
    Promise.resolve({ subscription: ACTIVE_ON_PLUS }),
  ),
  unlinkSubscription: vi.fn<SubscriptionClient['unlinkSubscription']>(() =>
    Promise.resolve(createResponse()),
  ),
  createPortalSession: vi.fn<SubscriptionClient['createPortalSession']>(() =>
    Promise.resolve(PORTAL_URL),
  ),
})

const mounted: VueWrapper[] = []

afterEach(() => {
  mounted.splice(0).forEach((one) => one.unmount())
})

const mountCard = (props: InstanceType<typeof SubscriptionCard>['$props']) => {
  const wrapper = mount(SubscriptionCard, { props, attachTo: document.body })
  mounted.push(wrapper)
  return wrapper
}

const render = async (
  response: SubscriptionResponse,
  extra: { isPurchaseBlocked?: boolean } = {},
  selectPlans: (plans: typeof PLANS) => typeof PLANS = (plans) => plans,
) => {
  const client = createClient(() => Promise.resolve(response))
  client.listPlans.mockResolvedValue(selectPlans(PLANS))
  const openExternal = vi.fn<PluginContext['identity']['openExternal']>(() =>
    Promise.resolve(asValue(null)),
  )
  const wrapper = mountCard({ client, openExternal, now: () => NOW, ...extra })
  await flushPromises()
  return { wrapper, client, openExternal }
}

const findChoose = (wrapper: VueWrapper, size?: string) =>
  wrapper
    .findAll('button')
    .find((one) => one.attributes('aria-label')?.startsWith(`Choose ${size ?? ''}`) === true)

const choosePeriod = async (root: ParentNode, text: string) => {
  Array.from(root.querySelectorAll<HTMLElement>('[role="radio"]'))
    .find((one) => one.textContent?.trim() === text)
    ?.click()
  await flushPromises()
}

const getChooseNames = (wrapper: VueWrapper): string[] =>
  wrapper
    .findAll('button')
    .map((one) => one.attributes('aria-label') ?? '')
    .filter((name) => name.startsWith('Choose '))

const getRowNames = (wrapper: VueWrapper): string[] =>
  wrapper.findAll('.subscription__row .subscription__name').map((one) => one.text())

const getRow = (wrapper: VueWrapper, name: string): string =>
  wrapper
    .findAll('.subscription__row')
    .find((row) => row.find('.subscription__name').text() === name)
    ?.text() ?? ''

const getRowText = (wrapper: VueWrapper, name: string): string =>
  wrapper
    .findAll('.subscription__row')
    .find((row) => row.find('.subscription__name').text() === name)
    ?.findAll('.subscription__name, .subscription__price, .subscription__billed')
    .map((part) => part.text().replace(/\s+/g, ' '))
    .join(' ') ?? ''

const getContent = (wrapper: VueWrapper) => wrapper.get('.subscription__content')

const findCancel = (wrapper: VueWrapper) =>
  wrapper.findAll('button').find((one) => one.text() === 'Cancel')

const toggleMenu = async (wrapper: VueWrapper) => {
  const trigger = wrapper.find('button[aria-label="More actions"]')
  if (trigger.exists()) await trigger.trigger('click')
  await flushPromises()
}

const findMenuItem = (text: string) =>
  Array.from(document.body.querySelectorAll<HTMLElement>('[role="menuitem"]')).find(
    (one) => one.textContent?.trim() === text,
  )

const hasMenuItem = async (wrapper: VueWrapper, text: string) => {
  await toggleMenu(wrapper)
  const isThere = findMenuItem(text) !== undefined
  await toggleMenu(wrapper)
  return isThere
}

const findHeaderButton = (wrapper: VueWrapper, name: string) =>
  wrapper.find(`.island-card__aside button[aria-label="${name}"]`)

const hasHeaderButton = (wrapper: VueWrapper, name: string) =>
  findHeaderButton(wrapper, name).exists()

const findChangeDialog = () => document.body.querySelector<HTMLElement>('[role="dialog"]')

const getPlanItems = () =>
  Array.from(findChangeDialog()?.querySelectorAll<HTMLButtonElement>('.subscription__offer') ?? [])

const getPlanName = (item: Element): string => {
  const name = Array.from(item.querySelector('.subscription__name')?.childNodes ?? []).find(
    (node) => node.textContent?.trim() !== '',
  )
  return name?.textContent?.trim() ?? ''
}

const getPlanChoices = (): string[] => getPlanItems().map(getPlanName)

const openPlans = async (wrapper: VueWrapper) => {
  await findHeaderButton(wrapper, 'Change plan').trigger('click')
  await flushPromises()
}

const choosePlan = async (wrapper: VueWrapper, size: string, period = 'Monthly') => {
  await openPlans(wrapper)
  await choosePeriod(findChangeDialog() ?? document.body, period)
  getPlanItems()
    .find((one) => getPlanName(one) === size)
    ?.click()
  await flushPromises()
}

const findSwitchDialog = () => document.body.querySelector<HTMLElement>('[role="alertdialog"]')

const getSwitchFacts = (): string[] =>
  Array.from(findSwitchDialog()?.querySelectorAll('dt') ?? []).map(
    (term) => `${term.textContent} — ${term.nextElementSibling?.textContent ?? ''}`,
  )

const answerSwitch = async (text: string) => {
  Array.from(findSwitchDialog()?.querySelectorAll('button') ?? [])
    .find((one) => one.textContent?.trim() === text)
    ?.click()
  await flushPromises()
}

const changePlanTo = async (wrapper: VueWrapper, size: string) => {
  await choosePlan(wrapper, size)
  await answerSwitch(`Switch to ${size} monthly`)
}

const ENDED = createResponse({ phase: 'deleted' })

const findLink = (wrapper: VueWrapper, text: string) =>
  wrapper.findAll('.sync-start__link').find((one) => one.text() === text)

const getHeadings = (wrapper: VueWrapper): string[] =>
  wrapper.findAll('h3').map((one) => one.text())

const getLinkNames = (wrapper: VueWrapper): string[] =>
  wrapper.findAll('.sync-start__link').map((one) => one.text())

const findDialog = (name: string) =>
  Array.from(document.body.querySelectorAll<HTMLElement>('[role="dialog"]')).find(
    (one) => one.querySelector('h2')?.textContent === name,
  )

const clickIn = async (root: ParentNode | undefined, name: string) => {
  Array.from(root?.querySelectorAll<HTMLButtonElement>('button') ?? [])
    .find((one) => (one.getAttribute('aria-label') ?? one.textContent.trim()).startsWith(name))
    ?.click()
  await flushPromises()
}

const openBuyDialog = async (wrapper: VueWrapper) => {
  await findLink(wrapper, 'Choose a plan')?.trigger('click')
  await flushPromises()
  return findDialog('Choose a plan')
}

const subscribeTo = async (wrapper: VueWrapper, size: string, period = 'Monthly') => {
  const dialog = await openBuyDialog(wrapper)
  await clickIn(dialog, period)
  await clickIn(dialog, size)
  await clickIn(dialog, 'Subscribe')
}

describe('SubscriptionCard', () => {
  it('shows the title Numen Sync', async () => {
    const { wrapper } = await render(createResponse())

    expect(wrapper.text()).toContain('Numen Sync')
  })

  it('says what Numen Sync does with two links and no badge when there has been no subscription', async () => {
    const { wrapper } = await render(createResponse({ phase: 'none' }))

    expect(wrapper.find('.subscription__badge').exists()).toBe(false)
    expect(wrapper.text()).not.toContain('No subscription')
    expect(getHeadings(wrapper)).toContain('Sync your vaults between your devices')
    expect(wrapper.text()).toContain('Pick the storage you need, change it any time.')
    expect(getLinkNames(wrapper)).toStrictEqual(['Choose a plan', 'I have a key'])
    expect(findChoose(wrapper)).toBeUndefined()
    expect(wrapper.find('form.subscription__key').exists()).toBe(false)
  })

  it('has no badge and says until when the active subscription is paid', async () => {
    const { wrapper } = await render(ACTIVE_ON_PLUS)

    expect(wrapper.find('.subscription__badge').exists()).toBe(false)
    expect(getRow(wrapper, 'Renews')).toContain('December 23, 2026')
    expect(findChoose(wrapper)).toBeUndefined()
  })

  it('shows Change plan and Manage subscription in the header and draws no "..." with nothing left in it', async () => {
    const { wrapper } = await render(ACTIVE_ON_PLUS)

    expect(hasHeaderButton(wrapper, 'Change plan')).toBe(true)
    expect(hasHeaderButton(wrapper, 'Manage subscription')).toBe(true)
    expect(wrapper.find('button[aria-label="More actions"]').exists()).toBe(false)
  })

  it('opens the plans to change to with the header button Change plan', async () => {
    const { wrapper } = await render(ACTIVE_ON_PLUS)

    await openPlans(wrapper)

    expect(findChangeDialog()?.querySelector('h2')?.textContent).toBe('Change plan')
  })

  it('shows the plan, the space used as a bar and the end of the paid period as rows', async () => {
    const { wrapper } = await render(ACTIVE_ON_PLUS)

    expect(getRow(wrapper, 'Plan')).toContain('100 GB, $10 / month, billed monthly')
    expect(getRow(wrapper, 'Storage')).toContain('Space used by your synced vaults')
    expect(getRow(wrapper, 'Storage')).toContain('2 GB of 100 GB')
    expect(wrapper.get('[role="progressbar"]').attributes('aria-valuenow')).toBe('2')
  })

  it('says when the changes stop in the grace phase and offers to buy', async () => {
    const { wrapper } = await render(
      createResponse({
        phase: 'grace',
        periodEndAt: '2026-11-20T12:00:00Z',
        writesEndAt: '2026-11-27T12:00:00Z',
      }),
    )

    expect(wrapper.text()).toContain('Ended')
    expect(wrapper.text()).toContain(
      'The subscription ended on November 20, 2026. Changes are sent until November 27, 2026, then the vaults in the cloud can only be read.',
    )
    expect(findChoose(wrapper)).toBeDefined()
  })

  it('says the vaults can only be read and when the cloud deletes them, and offers to buy', async () => {
    const { wrapper } = await render(
      createResponse({
        phase: 'readOnly',
        periodEndAt: '2026-11-13T12:00:00Z',
        writesEndAt: '2026-11-20T12:00:00Z',
        deleteAt: '2027-01-19T12:00:00Z',
      }),
    )

    expect(wrapper.text()).toContain('Read only')
    expect(wrapper.text()).toContain(
      'The subscription ended on November 13, 2026. The vaults in the cloud can only be read and changes stay on this device. The cloud deletes them on January 19, 2027.',
    )
    expect(findChoose(wrapper)).toBeDefined()
  })

  it('says the cloud deleted the vaults and offers to buy', async () => {
    const { wrapper } = await render(createResponse({ phase: 'deleted' }))

    expect(wrapper.text()).toContain('Deleted')
    expect(wrapper.text()).toContain(
      'The cloud deleted your vaults. Buy a subscription to sync again.',
    )
    expect(findChoose(wrapper)).toBeDefined()
  })

  it('asks for an identity and offers nothing when the device has none', async () => {
    const { wrapper } = await render(createResponse({ hasIdentity: false, phase: '' }))

    expect(wrapper.text()).toContain(
      'Sync your vaults between your devices. Notes and files are encrypted on your devices before they leave them. Create an identity in the card above to start.',
    )
    expect(wrapper.find('.subscription__badge').exists()).toBe(false)
    expect(getHeadings(wrapper)).toContain('No identity on this device')
    expect(findChoose(wrapper)).toBeUndefined()
  })

  it('says the server cannot be reached and offers nothing', async () => {
    const client = createClient(() =>
      Promise.reject(
        Object.assign(new ReportedError('Could not reach the sync server'), {
          code: 'unavailable',
        }),
      ),
    )
    const wrapper = mountCard({
      client,
      openExternal: vi.fn(() => Promise.resolve(asValue(null))),
      now: () => NOW,
    })
    await flushPromises()

    expect(wrapper.find('.subscription__badge').exists()).toBe(false)
    expect(wrapper.text()).toContain('The sync server is not available.')
    expect(getHeadings(wrapper)).toContain('The sync server is not available.')
    expect(wrapper.text()).not.toContain('Could not connect')
    expect(findChoose(wrapper)).toBeUndefined()
  })

  it('says why the subscription could not be read when the read failed for another reason', async () => {
    const client = createClient(() =>
      Promise.reject(new ReportedError('Something went wrong in Numen Sync.')),
    )
    const wrapper = mountCard({
      client,
      openExternal: vi.fn(() => Promise.resolve(asValue(null))),
      now: () => NOW,
    })
    await flushPromises()

    expect(wrapper.text()).toContain(
      'The subscription could not be read: Something went wrong in Numen Sync.',
    )
    expect(wrapper.text()).not.toContain('The sync server is not available.')
    expect(wrapper.find('[role="alert"]').exists()).toBe(false)
  })

  it('opens the payment page of the plan subscribed to in Choose a plan and waits', async () => {
    const { wrapper, client, openExternal } = await render(createResponse({ phase: 'none' }))

    await subscribeTo(wrapper, '100 GB')

    expect(client.createCheckout).toHaveBeenCalledExactlyOnceWith('plus', expect.any(String))
    expect(openExternal).toHaveBeenCalledExactlyOnceWith(CHECKOUT_URL)
    expect(findDialog('Choose a plan')).toBeUndefined()
    expect(wrapper.get('[role="status"]').text()).toBe(
      'Finish the payment in your browser. This card updates by itself.',
    )
    expect(wrapper.text()).toContain('Pick the storage you need')
    expect(getLinkNames(wrapper)).toStrictEqual(['Choose a plan', 'I have a key'])
    expect(getContent(wrapper).attributes('inert')).toBeDefined()
  })

  it('buys the yearly plan of the tile picked in Choose a plan', async () => {
    const { wrapper, client } = await render(createResponse({ phase: 'none' }))

    await subscribeTo(wrapper, '250 GB', 'Yearly')

    expect(client.createCheckout).toHaveBeenCalledExactlyOnceWith('pro-yearly', expect.any(String))
  })

  it('buys nothing when Choose a plan is closed', async () => {
    const { wrapper, client } = await render(createResponse({ phase: 'none' }))

    await clickIn(await openBuyDialog(wrapper), 'Close')

    expect(findDialog('Choose a plan')).toBeUndefined()
    expect(client.createCheckout).not.toHaveBeenCalled()
    expect(wrapper.find('[role="status"]').exists()).toBe(false)
  })

  it('gives the links back and stops waiting when the person cancels', async () => {
    const { wrapper } = await render(createResponse({ phase: 'none' }))
    await subscribeTo(wrapper, '100 GB')

    await findCancel(wrapper)?.trigger('click')

    expect(wrapper.find('[role="status"]').exists()).toBe(false)
    expect(findCancel(wrapper)).toBeUndefined()
    expect(getContent(wrapper).attributes('inert')).toBeUndefined()
    expect(getLinkNames(wrapper)).toStrictEqual(['Choose a plan', 'I have a key'])
  })

  it('opens the payment page and waits when the person buys after the subscription ended', async () => {
    const { wrapper, client, openExternal } = await render(ENDED)

    await findChoose(wrapper, '100 GB')?.trigger('click')
    await flushPromises()

    expect(client.createCheckout).toHaveBeenCalledExactlyOnceWith('plus', expect.any(String))
    expect(openExternal).toHaveBeenCalledExactlyOnceWith(CHECKOUT_URL)
    expect(wrapper.get('[role="status"]').text()).toBe(
      'Finish the payment in your browser. This card updates by itself.',
    )
    expect(getChooseNames(wrapper)).toHaveLength(3)
    expect(getContent(wrapper).attributes('inert')).toBeDefined()
  })

  it('gives the plan rows back and stops waiting when the person cancels', async () => {
    const { wrapper } = await render(ENDED)
    await findChoose(wrapper, '100 GB')?.trigger('click')
    await flushPromises()

    await findCancel(wrapper)?.trigger('click')

    expect(wrapper.find('[role="status"]').exists()).toBe(false)
    expect(findCancel(wrapper)).toBeUndefined()
    expect(getContent(wrapper).attributes('inert')).toBeUndefined()
    expect(getChooseNames(wrapper)).toHaveLength(3)
  })

  it('shows each monthly plan as a row to click with the size and the price, and no name', async () => {
    const { wrapper } = await render(ENDED)

    expect(wrapper.findAll('.subscription__row')).toHaveLength(3)
    expect(getRowText(wrapper, '10 GB')).toBe('10 GB $5 / month')
    expect(getRowText(wrapper, '100 GB')).toBe('100 GB $10 / month')
    expect(getRowText(wrapper, '250 GB')).toBe('250 GB $15 / month')
    expect(getChooseNames(wrapper)).toStrictEqual([
      'Choose 10 GB, $5 / month',
      'Choose 100 GB, $10 / month',
      'Choose 250 GB, $15 / month',
    ])
    expect(wrapper.text()).not.toContain('Choose')
    expect(wrapper.text()).not.toContain('plus')
  })

  it('switches the plans to yearly with the price for a month and the price of the year under it', async () => {
    const { wrapper, client } = await render(ENDED)
    const monthly = wrapper.findAll('[role="radio"]').find((one) => one.text() === 'Monthly')
    expect(monthly?.attributes('aria-checked')).toBe('true')
    expect(wrapper.get('.subscription__period').text()).toContain('Save 20%')

    await choosePeriod(wrapper.element, 'Yearly')

    expect(getRowText(wrapper, '10 GB')).toBe('10 GB $4 / month billed $48 yearly')
    expect(getChooseNames(wrapper)).toStrictEqual([
      'Choose 10 GB, $4 / month, billed $48 yearly',
      'Choose 100 GB, $8 / month, billed $96 yearly',
      'Choose 250 GB, $12 / month, billed $144 yearly',
    ])
    await findChoose(wrapper, '100 GB')?.trigger('click')
    await flushPromises()
    expect(client.createCheckout).toHaveBeenCalledExactlyOnceWith('plus-yearly', expect.any(String))
  })

  it('has no switch and no saving when the server sells one period only', async () => {
    const { wrapper, client } = await render(ENDED, {}, (plans) =>
      plans.filter((plan) => plan.period === 'month'),
    )

    expect(client.listPlans).toHaveBeenCalledOnce()
    expect(wrapper.find('[role="radiogroup"]').exists()).toBe(false)
    expect(wrapper.text()).not.toContain('Save')
    expect(getChooseNames(wrapper)).toHaveLength(3)
  })

  it('keeps the plan rows in place under the waiting layer while the payment page is being opened', async () => {
    const { wrapper, client, openExternal } = await render(ENDED)
    client.createCheckout.mockReturnValue(new Promise<string>(() => undefined))

    await findChoose(wrapper, '100 GB')?.trigger('click')
    await flushPromises()

    expect(getChooseNames(wrapper)).toHaveLength(3)
    expect(getContent(wrapper).attributes('inert')).toBeDefined()
    expect(wrapper.get('[role="status"]').text()).toBe(
      'Finish the payment in your browser. This card updates by itself.',
    )
    await findCancel(wrapper)?.trigger('click')
    expect(getContent(wrapper).attributes('inert')).toBeUndefined()
    expect(openExternal).not.toHaveBeenCalled()
  })

  it('shows the rows of an active subscription in the order plan, renewal, storage', async () => {
    const { wrapper } = await render(ACTIVE_ON_PLUS)

    expect(getRowNames(wrapper)).toStrictEqual(['Plan', 'Renews', 'Storage'])
  })

  it('offers a plan by itself when the identity is created while the card is open', async () => {
    let answer = createResponse({ hasIdentity: false, phase: '' })
    const client = createClient(() => Promise.resolve(answer))
    const wrapper = mountCard({
      client,
      openExternal: vi.fn(() => Promise.resolve(asValue(null))),
      now: () => NOW,
      refreshMs: { noIdentity: 50, ready: 60_000, unreachable: 60_000 },
    })
    await flushPromises()
    expect(wrapper.text()).toContain(
      'Sync your vaults between your devices. Notes and files are encrypted on your devices before they leave them. Create an identity in the card above to start.',
    )

    answer = createResponse({ phase: 'none' })
    await vi.waitFor(() => expect(findLink(wrapper, 'Choose a plan')).toBeDefined())

    expect(wrapper.text()).not.toContain('Create an identity')
  })

  it('says the server is not available and opens the settings from the card', async () => {
    const client = createClient(() =>
      Promise.reject(
        Object.assign(new ReportedError('Could not reach the sync server'), {
          code: 'unavailable',
        }),
      ),
    )
    const openSettings = vi.fn<() => void>()
    const wrapper = mountCard({
      client,
      openExternal: vi.fn(() => Promise.resolve(asValue(null))),
      now: () => NOW,
      settings: {
        get: <T>() => 'https://sync.numen.md' as T,
        onChange: () => ({ dispose: () => undefined }),
      },
      openSettings,
      refreshMs: { noIdentity: 60_000, ready: 60_000, unreachable: 60_000 },
    })
    await flushPromises()

    expect(wrapper.text()).toContain('The sync server is not available.')
    expect(wrapper.text()).not.toContain('30 seconds')
    await wrapper
      .findAll('button')
      .find((one) => one.text() === 'Open the settings')
      ?.trigger('click')
    expect(openSettings).toHaveBeenCalledOnce()
  })

  it('offers every plan to choose with its size in Choose a plan when there is no subscription', async () => {
    const { wrapper } = await render(createResponse({ phase: 'none' }))

    const dialog = await openBuyDialog(wrapper)

    expect(
      Array.from(dialog?.querySelectorAll('.plan-tile') ?? []).map((one) =>
        one.getAttribute('aria-label'),
      ),
    ).toStrictEqual(['10 GB', '100 GB', '250 GB'])
    expect(hasHeaderButton(wrapper, 'Change plan')).toBe(false)
  })

  it('lists every plan in Change plan with its size and price, the current one marked and not to choose', async () => {
    const { wrapper } = await render(ACTIVE_ON_PLUS)

    await openPlans(wrapper)

    expect(findChangeDialog()?.querySelector('h2')?.textContent).toBe('Change plan')
    expect(getPlanChoices()).toStrictEqual(['10 GB', '100 GB', '250 GB'])
    expect(
      getPlanItems().map((one) => one.querySelector('.subscription__price')?.textContent?.trim()),
    ).toStrictEqual(['$5 / month', '$10 / month', '$15 / month'])
    const current = getPlanItems().filter((one) => one.disabled)
    expect(current.map(getPlanName)).toStrictEqual(['100 GB'])
    expect(current[0]?.textContent).toContain('Current plan')
  })

  it('offers the same size with the other period and starts on the period of a yearly plan', async () => {
    const { wrapper } = await render(createResponse({ ...ACTIVE_ON_PLUS, plan: 'plus-yearly' }))

    await openPlans(wrapper)

    expect(getRow(wrapper, 'Plan')).toContain('100 GB, $8 / month, billed yearly')
    expect(getPlanItems().find((one) => one.disabled)?.textContent).toContain('$96')
    await choosePeriod(findChangeDialog() ?? document.body, 'Monthly')
    expect(getPlanItems().filter((one) => one.disabled)).toStrictEqual([])
    getPlanItems()
      .find((one) => getPlanName(one) === '100 GB')
      ?.click()
    await flushPromises()
    expect(findSwitchDialog()?.querySelector('h2')?.textContent).toBe('Switch to 100 GB monthly?')
    expect(getSwitchFacts()).toContain(
      'Next invoice — The adjustment will be applied to your next invoice',
    )
  })

  it('discards a plan chosen on the previous server before confirming a switch', async () => {
    const client = createClient(() => Promise.resolve(ACTIVE_ON_PLUS))
    let notify!: (address: string) => void
    const wrapper = mountCard({
      client,
      openExternal: () => Promise.resolve(asValue(null)),
      settings: {
        get: () => '' as never,
        onChange: (_key, handler) => {
          notify = handler as (address: string) => void
          return { dispose: vi.fn() }
        },
      },
    })
    await flushPromises()
    await choosePlan(wrapper, '250 GB')
    expect(findSwitchDialog()).not.toBeNull()
    notify('https://other.example')
    await flushPromises()
    expect(findSwitchDialog()).toBeNull()
    expect(findChangeDialog()).toBeNull()
    expect(client.changePlan).not.toHaveBeenCalled()
  })

  it('asks before it changes the plan, with the plan now, the new plan, when the adjustment applies', async () => {
    const { wrapper, client } = await render(ACTIVE_ON_PLUS)

    await choosePlan(wrapper, '250 GB', 'Yearly')

    expect(findChangeDialog()).toBeNull()
    expect(findSwitchDialog()?.querySelector('h2')?.textContent).toBe('Switch to 250 GB yearly?')
    expect(getSwitchFacts()).toStrictEqual([
      'Now — 100 GB, $10 / month',
      'New plan — 250 GB, $12 / month, billed $144 yearly',
      'Charged now — The difference for the rest of this period, to the card on file',
    ])
    expect(client.changePlan).not.toHaveBeenCalled()
    expect(getRow(wrapper, 'Plan')).toContain('100 GB,')
  })

  it('omits the adjustment when the server provides no timing', async () => {
    const { wrapper } = await render(ACTIVE_ON_PLUS)
    await choosePlan(wrapper, '10 GB')
    expect(getSwitchFacts()).toStrictEqual([
      'Now — 100 GB, $10 / month',
      'New plan — 10 GB, $5 / month',
    ])
  })

  it('keeps the plan and asks the server nothing when the switch is cancelled', async () => {
    const { wrapper, client } = await render(ACTIVE_ON_PLUS)
    await choosePlan(wrapper, '250 GB')

    await answerSwitch('Cancel')

    expect(findSwitchDialog()).toBeNull()
    expect(client.changePlan).not.toHaveBeenCalled()
    expect(getRow(wrapper, 'Plan')).toContain('100 GB,')
  })

  it('does not ask to switch to the current plan', async () => {
    const { wrapper } = await render(ACTIVE_ON_PLUS)

    await choosePlan(wrapper, '100 GB')

    expect(findSwitchDialog()).toBeNull()
  })

  it('unlinks a member’s key and renders the entitlement returned by the server', async () => {
    const { wrapper, client, openExternal } = await render({
      ...ACTIVE_ON_PLUS,
      role: 'member',
      actions: ['unlink'],
    })
    expect(wrapper.text()).toContain('Paid by the buyer of the key')
    await toggleMenu(wrapper)
    expect(hasHeaderButton(wrapper, 'Manage subscription')).toBe(false)
    expect(hasHeaderButton(wrapper, 'Change plan')).toBe(false)
    findMenuItem('Unlink key')?.click()
    await flushPromises()
    expect(findSwitchDialog()?.querySelector('h2')?.textContent).toBe('Unlink the key?')
    expect(client.unlinkSubscription).not.toHaveBeenCalled()
    await answerSwitch('Unlink key')
    expect(client.unlinkSubscription).toHaveBeenCalledOnce()
    expect(findLink(wrapper, 'I have a key')).toBeDefined()
    expect(wrapper.text()).not.toContain('Paid by the buyer of the key')
    expect(openExternal).not.toHaveBeenCalled()
  })

  it('does not unlink the key when the person cancels the question', async () => {
    const { wrapper, client } = await render({
      ...ACTIVE_ON_PLUS,
      role: 'member',
      actions: ['unlink'],
    })
    await toggleMenu(wrapper)
    findMenuItem('Unlink key')?.click()
    await flushPromises()

    await answerSwitch('Cancel')

    expect(findSwitchDialog()).toBeNull()
    expect(client.unlinkSubscription).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain('Paid by the buyer of the key')
  })

  it('keeps the entitlement and reports the error if unlink fails', async () => {
    const { wrapper, client } = await render({
      ...ACTIVE_ON_PLUS,
      role: 'member',
      actions: ['unlink'],
    })
    client.unlinkSubscription.mockRejectedValueOnce(new ReportedError('Could not unlink the key'))
    await toggleMenu(wrapper)
    findMenuItem('Unlink key')?.click()
    await flushPromises()
    await answerSwitch('Unlink key')
    expect(wrapper.get('[role="alert"]').text()).toContain('Could not unlink the key')
    expect(await hasMenuItem(wrapper, 'Unlink key')).toBe(true)
  })

  it('shows no subscription actions when an older server omits them', async () => {
    const { wrapper } = await render({ ...ACTIVE_ON_PLUS, actions: undefined })
    expect(wrapper.find('button[aria-label="More actions"]').exists()).toBe(false)
    expect(hasHeaderButton(wrapper, 'Change plan')).toBe(false)
    expect(hasHeaderButton(wrapper, 'Manage subscription')).toBe(false)
  })

  it('uses the supplied actions even when the role or phase changes', async () => {
    const { wrapper } = await render({
      ...ACTIVE_ON_PLUS,
      phase: 'grace',
      role: 'member',
      actions: ['changePlan', 'openBillingPortal'],
    })
    await toggleMenu(wrapper)
    expect(hasHeaderButton(wrapper, 'Change plan')).toBe(true)
    expect(hasHeaderButton(wrapper, 'Manage subscription')).toBe(true)
    expect(findMenuItem('Unlink key')).toBeUndefined()
  })

  it('offers one Manage subscription and no plan to choose while the subscription is active', async () => {
    const { wrapper } = await render(ACTIVE_ON_PLUS)

    expect(hasHeaderButton(wrapper, 'Manage subscription')).toBe(true)
    expect(findChoose(wrapper)).toBeUndefined()
  })

  it('changes the plan once the switch is confirmed, without opening a browser', async () => {
    const { wrapper, client, openExternal } = await render(ACTIVE_ON_PLUS)

    await changePlanTo(wrapper, '250 GB')

    expect(client.changePlan).toHaveBeenCalledExactlyOnceWith('pro', expect.any(String))
    expect(openExternal).not.toHaveBeenCalled()
    expect(getRow(wrapper, 'Plan')).toContain('250 GB, $15 / month, billed monthly')
    expect(findSwitchDialog()).toBeNull()
    expect(hasHeaderButton(wrapper, 'Change plan')).toBe(true)
  })

  it('shows the problem of a refused change and keeps the plan', async () => {
    const { wrapper, client } = await render(ACTIVE_ON_PLUS)
    client.changePlan.mockRejectedValue(
      Object.assign(new ReportedError('Could not reach the sync server'), { code: 'unavailable' }),
    )

    await changePlanTo(wrapper, '250 GB')

    expect(wrapper.find('[role="alert"]').text()).toContain('Could not reach the sync server')
    expect(getRow(wrapper, 'Plan')).toContain('100 GB, $10 / month')
  })

  it('shows why the server refused the change when the subscription reads the same', async () => {
    const { wrapper, client } = await render(ACTIVE_ON_PLUS)
    client.changePlan.mockRejectedValue(
      Object.assign(new ReportedError('the account has no active subscription to change'), {
        code: 'failed_precondition',
      }),
    )

    await changePlanTo(wrapper, '250 GB')

    expect(wrapper.find('[role="alert"]').text()).toBe(
      'the account has no active subscription to change',
    )
    expect(getRow(wrapper, 'Plan')).toContain('100 GB,')
  })

  it('shows the used space above the plan, says the cloud is full and offers a larger plan', async () => {
    const { wrapper } = await render(
      createResponse({
        ...ACTIVE_ON_PLUS,
        plan: 'basic',
        quotaBytes: 10 * GIB,
        usedBytes: 20 * GIB,
      }),
    )

    expect(getRow(wrapper, 'Storage')).toContain('20 GB of 10 GB')
    expect(wrapper.get('[role="progressbar"]').attributes('aria-valuenow')).toBe('100')
    expect(wrapper.text()).toContain(
      'Cloud storage is full: changes stay on this device. Move to a larger plan to keep syncing.',
    )
    await openPlans(wrapper)
    expect(
      getPlanItems()
        .filter((one) => !one.disabled)
        .map(getPlanName),
    ).toStrictEqual(['100 GB', '250 GB'])
  })

  it('does not say the cloud is full while there is room', async () => {
    const { wrapper } = await render(ACTIVE_ON_PLUS)

    expect(wrapper.text()).not.toContain('Cloud storage is full')
  })

  it('shows the plan of an ended subscription with the plans to choose and none to change', async () => {
    const { wrapper } = await render(
      createResponse({
        phase: 'grace',
        periodEndAt: '2026-11-20T12:00:00Z',
        writesEndAt: '2026-11-27T12:00:00Z',
        plan: 'plus',
        quotaBytes: 100 * GIB,
      }),
    )

    expect(getRow(wrapper, 'Plan')).toContain('100 GB, $10 / month, billed monthly')
    expect(findChoose(wrapper, '100 GB')).toBeDefined()
    expect(hasHeaderButton(wrapper, 'Change plan')).toBe(false)
  })

  it('shows only the size of a plan the client does not know', async () => {
    const { wrapper } = await render(
      createResponse({ ...ACTIVE_ON_PLUS, plan: 'gold', quotaBytes: 50 * GIB }),
    )

    expect(wrapper.text()).toContain('50 GB')
    expect(wrapper.text()).not.toContain('gold')
  })
})

const getKeyField = (): HTMLInputElement | null =>
  document.body.querySelector<HTMLInputElement>('[role="dialog"] input')

const openKeyDialog = async (wrapper: VueWrapper) => {
  await findLink(wrapper, 'I have a key')?.trigger('click')
  await flushPromises()
  return findDialog('I have a key')
}

const linkKeyInDialog = async (wrapper: VueWrapper, key: string) => {
  const dialog = await openKeyDialog(wrapper)
  const field = getKeyField()
  if (field === null) throw new Error('no key field')
  field.value = key
  field.dispatchEvent(new Event('input'))
  await flushPromises()
  await clickIn(dialog, 'Link key')
}

const typeKey = async (wrapper: VueWrapper, key: string) => {
  await wrapper.get('input#subscription-key').setValue(key)
  await wrapper.get('form.subscription__key').trigger('submit')
  await flushPromises()
}

describe('SubscriptionCard license key', () => {
  it('opens the key dialog with an empty field from I have a key while there is no subscription', async () => {
    const { wrapper } = await render(createResponse({ phase: 'none' }))

    const dialog = await openKeyDialog(wrapper)

    expect(dialog?.querySelector('label')?.textContent).toBe('License key')
    expect(getKeyField()?.value).toBe('')
    expect(
      Array.from(dialog?.querySelectorAll('button') ?? []).find(
        (one) => one.textContent.trim() === 'Link key',
      )?.disabled,
    ).toBe(true)
  })

  it('links the key typed in the dialog, closes it and shows the plan it brings', async () => {
    const { wrapper, client } = await render(createResponse({ phase: 'none' }))

    await linkKeyInDialog(wrapper, 'abcde-fghij')

    expect(client.linkSubscription).toHaveBeenCalledExactlyOnceWith('ABCDEFGHIJ')
    expect(getRow(wrapper, 'Plan')).toContain('100 GB,')
    expect(findDialog('I have a key')).toBeUndefined()
    expect(getLinkNames(wrapper)).toStrictEqual([])
  })

  it('says in the dialog why the server refused the key and keeps what was typed', async () => {
    const { wrapper, client } = await render(createResponse({ phase: 'none' }))
    client.linkSubscription.mockResolvedValue({
      subscription: createResponse({ phase: 'none' }),
      refusal: 'noSuchKey',
    })

    await linkKeyInDialog(wrapper, 'ABCDE')

    expect(findDialog('I have a key')?.querySelector('[role="alert"]')?.textContent).toContain(
      'No subscription has this key.',
    )
    expect(getKeyField()?.value).toBe('ABCDE')
  })

  it('opens the page about license keys from the key dialog', async () => {
    const { wrapper, openExternal } = await render(createResponse({ phase: 'none' }))

    await clickIn(await openKeyDialog(wrapper), 'About license keys')

    expect(openExternal).toHaveBeenCalledExactlyOnceWith('https://docs.numen.md/subscribe-sync/')
  })

  it('offers the key field under the plans when the subscription ended', async () => {
    const { wrapper, client } = await render(ENDED)

    expect(wrapper.find('label[for="subscription-key"]').text()).toBe('I have a key')
    expect(wrapper.get('form.subscription__key button').attributes('disabled')).toBeDefined()
    await typeKey(wrapper, 'abcde-fghij')

    expect(client.linkSubscription).toHaveBeenCalledExactlyOnceWith('ABCDEFGHIJ')
    expect(getRow(wrapper, 'Plan')).toContain('100 GB,')
    expect(wrapper.find('form.subscription__key').exists()).toBe(false)
  })

  it('has no key input while the subscription is active', async () => {
    const { wrapper } = await render(ACTIVE_ON_PLUS)

    expect(wrapper.find('form.subscription__key').exists()).toBe(false)
  })

  it('offers neither a plan nor a key, and says there is no subscription, where a purchase is not allowed', async () => {
    const { wrapper } = await render(createResponse({ phase: 'none' }), { isPurchaseBlocked: true })

    expect(wrapper.find('form.subscription__key').exists()).toBe(false)
    expect(findChoose(wrapper)).toBeUndefined()
    expect(getLinkNames(wrapper)).toStrictEqual([])
    expect(wrapper.text()).toContain('This identity has no subscription.')
    expect(wrapper.text()).not.toContain('Pick the storage you need')
  })
})

describe('SubscriptionCard trial and portal', () => {
  it('says the day the trial ends', async () => {
    const { wrapper } = await render(
      createResponse({ ...ACTIVE_ON_PLUS, isTrial: true, periodEndAt: '2026-12-07T12:00:00Z' }),
    )

    expect(getRow(wrapper, 'Trial until')).toContain('December 7, 2026')
    expect(wrapper.text()).not.toContain('Renews')
  })

  it('says that a canceled subscription is active until the end of the period and does not renew', async () => {
    const { wrapper } = await render(
      createResponse({ ...ACTIVE_ON_PLUS, isCanceled: true, periodEndAt: '2027-12-10T09:46:37Z' }),
    )

    expect(getRow(wrapper, 'Canceled — active until')).toContain('December 10, 2027')
    expect(wrapper.text()).not.toContain('Renews')
  })

  it('opens the portal in the browser with the header button Manage subscription', async () => {
    const { wrapper, openExternal } = await render(ACTIVE_ON_PLUS)

    await findHeaderButton(wrapper, 'Manage subscription').trigger('click')
    await flushPromises()

    expect(openExternal).toHaveBeenCalledExactlyOnceWith(PORTAL_URL)
  })

  it('opens the public billing login for a key-linked identity', async () => {
    const loginUrl = 'https://www.creem.io/portal/login'
    const { wrapper, client, openExternal } = await render({
      ...ACTIVE_ON_PLUS,
      role: 'member',
      actions: ['unlink', 'openBillingPortal'],
    })
    client.createPortalSession.mockResolvedValueOnce(loginUrl)

    await toggleMenu(wrapper)
    expect(hasHeaderButton(wrapper, 'Change plan')).toBe(false)
    expect(findMenuItem('Unlink key')).toBeDefined()
    await findHeaderButton(wrapper, 'Manage subscription').trigger('click')
    await flushPromises()

    expect(client.createPortalSession).toHaveBeenCalledOnce()
    expect(openExternal).toHaveBeenCalledExactlyOnceWith(loginUrl)
  })

  it('offers no portal to an identity without a subscription', async () => {
    const { wrapper } = await render(createResponse())

    expect(hasHeaderButton(wrapper, 'Manage subscription')).toBe(false)
  })
})
