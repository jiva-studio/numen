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
const createPlans = (name: string, gigabytes: number, monthCents: number, yearCents: number) => {
  const id = name.toLowerCase()
  const plan = { name, quotaBytes: gigabytes * GIB, currency: 'USD' }
  return [
    { ...plan, id, priceCents: monthCents, period: 'month' as const },
    { ...plan, id: `${id}-yearly`, priceCents: yearCents, period: 'year' as const },
  ]
}
const PLANS = [
  ...createPlans('Basic', 10, 500, 4800),
  ...createPlans('Light', 100, 1000, 9600).map((plan) => ({ ...plan, isChargedNow: false })),
  ...createPlans('Plus', 250, 1500, 14400).map((plan) => ({
    ...plan,
    isChargedNow: true,
    isRecommended: true,
  })),
]
const quotaOf = (plan: string): number => PLANS.find((one) => one.id === plan)?.quotaBytes ?? 0

const createResponse = (patch: Partial<SubscriptionResponse> = {}): SubscriptionResponse => ({
  hasIdentity: true,
  isChosen: true,
  phase: 'none',
  periodEndAt: '',
  writesEndAt: '',
  deleteAt: '',
  plan: '',
  quotaBytes: 0,
  usedBytes: 0,
  ...patch,
})

const ACTIVE_ON_LIGHT = createResponse({
  phase: 'active',
  role: 'owner',
  actions: ['changePlan', 'openBillingPortal'],
  periodEndAt: '2026-12-23T12:00:00Z',
  plan: 'light',
  quotaBytes: 100 * GIB,
  usedBytes: 2 * GIB,
})

const createClient = (answer: () => Promise<SubscriptionResponse>) => ({
  getSubscription: vi.fn<SubscriptionClient['getSubscription']>(answer),
  listPlans: vi.fn<SubscriptionClient['listPlans']>(() => Promise.resolve(PLANS)),
  changePlan: vi.fn<SubscriptionClient['changePlan']>((plan) =>
    Promise.resolve(createResponse({ ...ACTIVE_ON_LIGHT, plan, quotaBytes: quotaOf(plan) })),
  ),
  createCheckout: vi.fn<SubscriptionClient['createCheckout']>(() => Promise.resolve(CHECKOUT_URL)),
  linkSubscription: vi.fn<SubscriptionClient['linkSubscription']>(() =>
    Promise.resolve({ subscription: ACTIVE_ON_LIGHT }),
  ),
  resumeSubscription: vi.fn<SubscriptionClient['resumeSubscription']>(),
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
  extra: {
    isPurchaseBlocked?: boolean
    requireBackup?: (action: () => Promise<unknown>) => Promise<void>
  } = {},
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

const choosePeriod = async (root: ParentNode, text: string) => {
  Array.from(root.querySelectorAll<HTMLElement>('[role="radio"]'))
    .find((one) => one.textContent?.trim().startsWith(text) === true)
    ?.click()
  await flushPromises()
}

const findButton = (wrapper: VueWrapper, text: string) =>
  wrapper.findAll('.subscription__content button').find((one) => one.text() === text)

const getButtonNames = (wrapper: VueWrapper): string[] =>
  wrapper.findAll('.subscription__actions button').map((one) => one.text())

const getRowNames = (wrapper: VueWrapper): string[] =>
  wrapper.findAll('.subscription__row .subscription__name').map((one) => one.text())

const getRow = (wrapper: VueWrapper, name: string): string =>
  wrapper
    .findAll('.subscription__row')
    .find((row) => row.find('.subscription__name').text() === name)
    ?.text() ?? ''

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

const findHeaderAction = (wrapper: VueWrapper, label: string) =>
  wrapper.find(`.island-card__aside button[aria-label="${label}"]`)

const pressHeaderAction = async (wrapper: VueWrapper, label: string) => {
  await findHeaderAction(wrapper, label).trigger('click')
  await flushPromises()
}

const chooseMenuItem = async (wrapper: VueWrapper, text: string) => {
  await toggleMenu(wrapper)
  findMenuItem(text)?.click()
  await flushPromises()
}

const findChangeDialog = () =>
  Array.from(document.body.querySelectorAll<HTMLElement>('[role="dialog"]')).find(
    (one) => one.querySelector('h2')?.textContent === 'Choose a plan',
  ) ?? null

const getPlanItems = () =>
  Array.from(findChangeDialog()?.querySelectorAll<HTMLButtonElement>('.plan-tile') ?? [])

const getPlanName = (item: Element): string => item.getAttribute('aria-label') ?? ''

const getPlanChoices = (): string[] => getPlanItems().map(getPlanName)

const openPlans = async (wrapper: VueWrapper) => {
  await pressHeaderAction(wrapper, 'Change plan')
}

const choosePlan = async (wrapper: VueWrapper, name: string, period = 'Monthly') => {
  await openPlans(wrapper)
  await choosePeriod(findChangeDialog() ?? document.body, period)
  getPlanItems()
    .find((one) => getPlanName(one) === name)
    ?.click()
  await flushPromises()
  await clickIn(findChangeDialog() ?? undefined, 'Change plan')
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

const changePlanTo = async (wrapper: VueWrapper, name: string) => {
  await choosePlan(wrapper, name)
  await answerSwitch(`Switch to ${name} monthly`)
}

const ENDED = createResponse({ phase: 'deleted' })

const READ_ONLY_ON_LIGHT = createResponse({
  phase: 'readOnly',
  role: 'owner',
  periodEndAt: '2026-11-13T12:00:00Z',
  writesEndAt: '2026-11-13T12:00:00Z',
  deleteAt: '2027-01-12T12:00:00Z',
  plan: 'light',
  quotaBytes: 100 * GIB,
})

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

const subscribeTo = async (wrapper: VueWrapper, name: string, period = 'Monthly') => {
  const dialog = await openBuyDialog(wrapper)
  await clickIn(dialog, period)
  await clickIn(dialog, name)
  await clickIn(dialog, 'Subscribe')
}

describe('SubscriptionCard', () => {
  it('shows the title Subscription', async () => {
    const { wrapper } = await render(createResponse())

    expect.soft(wrapper.text()).toContain('Subscription')
  })

  it('says what Numen Sync does with two links and no badge when there has been no subscription', async () => {
    const { wrapper } = await render(createResponse({ phase: 'none' }))

    expect.soft(wrapper.find('.subscription__badge').exists()).toBe(false)
    expect.soft(wrapper.text()).not.toContain('No subscription')
    expect.soft(getHeadings(wrapper)).toContain('One plan for sync and agent')
    expect.soft(wrapper.text()).toContain('with the Numen agent. Change the plan any time.')
    expect.soft(getLinkNames(wrapper)).toStrictEqual(['Choose a plan', 'I have a key'])
    expect.soft(wrapper.find('input').exists()).toBe(false)
  })
  it('offers to choose a plan without asking for the plans before the account server is chosen', async () => {
    const { wrapper, client } = await render(createResponse({ isChosen: false, phase: '' }))

    expect.soft(getLinkNames(wrapper)).toStrictEqual(['Choose a plan', 'I have a key'])
    expect.soft(client.listPlans).not.toHaveBeenCalled()

    await openBuyDialog(wrapper)

    expect.soft(client.listPlans).toHaveBeenCalledOnce()
  })

  it('has no badge and says until when the active subscription is paid', async () => {
    const { wrapper } = await render(ACTIVE_ON_LIGHT)

    expect.soft(wrapper.find('.subscription__badge').exists()).toBe(false)
    expect.soft(getRow(wrapper, 'Renews')).toContain('December 23, 2026')
    expect.soft(getButtonNames(wrapper)).toStrictEqual([])
  })
  it('shows Change plan and Manage subscription in the header, not in the "..." menu', async () => {
    const { wrapper } = await render(ACTIVE_ON_LIGHT)

    expect.soft(findHeaderAction(wrapper, 'Change plan').exists()).toBe(true)
    expect.soft(findHeaderAction(wrapper, 'Manage subscription').exists()).toBe(true)
    expect.soft(await hasMenuItem(wrapper, 'Change plan')).toBe(false)
    expect.soft(await hasMenuItem(wrapper, 'Manage subscription')).toBe(false)
  })
  it('opens the dialog of the plans from Change plan of the header', async () => {
    const { wrapper } = await render(ACTIVE_ON_LIGHT)

    await openPlans(wrapper)

    expect.soft(findChangeDialog()).not.toBeNull()
    expect.soft(
      Array.from(findChangeDialog()?.querySelectorAll('button') ?? []).map((one) =>
        one.textContent.trim(),
      ),
    ).toContain('Change plan')
  })
  it('shows the plan, the space used as a bar and the end of the paid period as rows', async () => {
    const { wrapper } = await render(ACTIVE_ON_LIGHT)

    expect.soft(getRow(wrapper, 'Plan')).toContain('Light, $10 / month, billed monthly')
    expect.soft(getRow(wrapper, 'Storage')).toContain('Space used by your synced vaults')
    expect.soft(getRow(wrapper, 'Storage')).toContain('2 GB of 100 GB')
    expect.soft(wrapper.get('[role="progressbar"]').attributes('aria-valuenow')).toBe('2')
  })

  it('says the payment failed, until when changes sync, and offers to update the payment method', async () => {
    const { wrapper, openExternal } = await render(
      createResponse({
        ...ACTIVE_ON_LIGHT,
        phase: 'grace',
        periodEndAt: '2026-11-20T12:00:00Z',
        writesEndAt: '2026-11-27T12:00:00Z',
      }),
    )

    expect.soft(wrapper.find('.subscription__badge').exists()).toBe(false)
    expect.soft(wrapper.get('.subscription__note').text()).toBe(
      'The payment did not go through. Changes keep syncing until November 27, 2026; update the payment method to keep syncing.',
    )
    await findButton(wrapper, 'Update payment method')?.trigger('click')
    await flushPromises()
    expect.soft(openExternal).toHaveBeenCalledExactlyOnceWith(PORTAL_URL)
  })
  it('says the vaults can only be read and when the cloud deletes them, and offers to renew', async () => {
    const { wrapper } = await render(READ_ONLY_ON_LIGHT)

    expect.soft(wrapper.find('.subscription__badge').exists()).toBe(false)
    expect.soft(wrapper.get('.subscription__note').text()).toBe(
      'Changes stay on this device. The cloud deletes your synced vaults on January 12, 2027.',
    )
    expect.soft(getRow(wrapper, 'Plan')).toContain(
      'Light, $10 / month, billed monthly — ended November 13, 2026',
    )
    expect.soft(getButtonNames(wrapper)).toStrictEqual([
      'Renew Light monthly',
      'Choose another plan',
      'I have a key',
    ])
  })
  it('says the cloud deleted the vaults and offers another plan and a key', async () => {
    const { wrapper } = await render(ENDED)

    expect.soft(wrapper.find('.subscription__badge').exists()).toBe(false)
    expect.soft(wrapper.get('.subscription__note').text()).toBe(
      'The cloud deleted your vaults. Buy a subscription to sync again.',
    )
    expect.soft(getButtonNames(wrapper)).toStrictEqual(['Choose another plan', 'I have a key'])
  })
  it('asks for an identity and offers nothing when the device has none', async () => {
    const { wrapper } = await render(createResponse({ hasIdentity: false, phase: '' }))

    expect.soft(wrapper.text()).toContain(
      'Sync your vaults between your devices. Notes and files are encrypted on your devices before they leave them.',
    )
    expect.soft(wrapper.find('.subscription__badge').exists()).toBe(false)
    expect.soft(getHeadings(wrapper)).toContain('No identity on this device')
  })

  it('says the server cannot be reached and offers nothing', async () => {
    const client = createClient(() =>
      Promise.reject(
        Object.assign(new ReportedError('Could not reach the account server'), {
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

    expect.soft(wrapper.find('.subscription__badge').exists()).toBe(false)
    expect.soft(wrapper.text()).toContain('The account server is not available.')
    expect.soft(getHeadings(wrapper)).toContain('The account server is not available.')
    expect.soft(wrapper.text()).not.toContain('Could not connect')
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

    expect.soft(wrapper.text()).toContain(
      'The subscription could not be read: Something went wrong in Numen Sync.',
    )
    expect.soft(wrapper.text()).not.toContain('The account server is not available.')
    expect.soft(wrapper.find('[role="alert"]').exists()).toBe(false)
  })

  it('opens the payment page of the plan subscribed to in Choose a plan and waits', async () => {
    const { wrapper, client, openExternal } = await render(createResponse({ phase: 'none' }))

    await subscribeTo(wrapper, 'Light')

    expect.soft(client.createCheckout).toHaveBeenCalledExactlyOnceWith('light', expect.any(String))
    expect.soft(openExternal).toHaveBeenCalledExactlyOnceWith(CHECKOUT_URL)
    expect.soft(findDialog('Choose a plan')).toBeUndefined()
    expect.soft(wrapper.get('[role="status"]').text()).toBe(
      'Finish the payment in your browser. This card updates by itself.',
    )
    expect.soft(wrapper.text()).toContain('Change the plan any time.')
    expect.soft(getLinkNames(wrapper)).toStrictEqual(['Choose a plan', 'I have a key'])
    expect.soft(getContent(wrapper).attributes('inert')).toBeDefined()
  })

  it('buys the yearly plan of the tile picked in Choose a plan', async () => {
    const { wrapper, client } = await render(createResponse({ phase: 'none' }))

    await subscribeTo(wrapper, 'Plus', 'Yearly')

    expect.soft(client.createCheckout).toHaveBeenCalledExactlyOnceWith('plus-yearly', expect.any(String))
  })

  it('buys the plan only once the backup of the identity is made', async () => {
    const waiting: (() => Promise<unknown>)[] = []
    const requireBackup = vi.fn((action: () => Promise<unknown>) => {
      waiting.push(action)
      return Promise.resolve()
    })
    const { wrapper, client } = await render(createResponse({ phase: 'none' }), { requireBackup })

    await subscribeTo(wrapper, 'Light')

    expect.soft(requireBackup).toHaveBeenCalledOnce()
    expect.soft(client.createCheckout).not.toHaveBeenCalled()
    await waiting[0]?.()
    expect.soft(client.createCheckout).toHaveBeenCalledExactlyOnceWith('light', expect.any(String))
  })

  it('buys nothing when Choose a plan is closed', async () => {
    const { wrapper, client } = await render(createResponse({ phase: 'none' }))

    await clickIn(await openBuyDialog(wrapper), 'Close')

    expect.soft(findDialog('Choose a plan')).toBeUndefined()
    expect.soft(client.createCheckout).not.toHaveBeenCalled()
    expect.soft(wrapper.find('[role="status"]').exists()).toBe(false)
  })

  it('gives the links back and stops waiting when the person cancels', async () => {
    const { wrapper } = await render(createResponse({ phase: 'none' }))
    await subscribeTo(wrapper, 'Light')

    await findCancel(wrapper)?.trigger('click')

    expect.soft(wrapper.find('[role="status"]').exists()).toBe(false)
    expect.soft(findCancel(wrapper)).toBeUndefined()
    expect.soft(getContent(wrapper).attributes('inert')).toBeUndefined()
    expect.soft(getLinkNames(wrapper)).toStrictEqual(['Choose a plan', 'I have a key'])
  })

  it('opens the payment page of the same plan and waits when the person renews', async () => {
    const { wrapper, client, openExternal } = await render(READ_ONLY_ON_LIGHT)

    await findButton(wrapper, 'Renew Light monthly')?.trigger('click')
    await flushPromises()

    expect.soft(client.createCheckout).toHaveBeenCalledExactlyOnceWith('light', expect.any(String))
    expect.soft(openExternal).toHaveBeenCalledExactlyOnceWith(CHECKOUT_URL)
    expect.soft(wrapper.get('[role="status"]').text()).toBe(
      'Finish the payment in your browser. This card updates by itself.',
    )
    expect.soft(getContent(wrapper).attributes('inert')).toBeDefined()
  })

  it('buys the plan picked in Choose another plan after the subscription ended', async () => {
    const { wrapper, client } = await render(ENDED)

    await findButton(wrapper, 'Choose another plan')?.trigger('click')
    await flushPromises()
    const dialog = findChangeDialog() ?? undefined
    await clickIn(dialog, 'Yearly')
    await clickIn(dialog, 'Plus')
    await clickIn(dialog, 'Subscribe')

    expect.soft(client.createCheckout).toHaveBeenCalledExactlyOnceWith('plus-yearly', expect.any(String))
    expect.soft(findChangeDialog()).toBeNull()
  })
  it('gives the actions back and stops waiting when the person cancels', async () => {
    const { wrapper } = await render(READ_ONLY_ON_LIGHT)
    await findButton(wrapper, 'Renew Light monthly')?.trigger('click')
    await flushPromises()

    await findCancel(wrapper)?.trigger('click')

    expect.soft(wrapper.find('[role="status"]').exists()).toBe(false)
    expect.soft(findCancel(wrapper)).toBeUndefined()
    expect.soft(getContent(wrapper).attributes('inert')).toBeUndefined()
    expect.soft(getButtonNames(wrapper)).toHaveLength(3)
  })

  it('closes Choose another plan when the server says that a payment failed', async () => {
    const client = createClient(() => Promise.resolve(READ_ONLY_ON_LIGHT))
    const wrapper = mountCard({
      client,
      openExternal: vi.fn(() => Promise.resolve(asValue(null))),
      now: () => NOW,
      refreshMs: { noIdentity: 60_000, ready: 50, unreachable: 60_000 },
    })
    await flushPromises()
    await findButton(wrapper, 'Choose another plan')?.trigger('click')
    await flushPromises()
    expect.soft(findDialog('Choose a plan')).toBeDefined()

    client.getSubscription.mockResolvedValue({ ...READ_ONLY_ON_LIGHT, isPaymentFailed: true })
    await vi.waitFor(() => expect.soft(wrapper.text()).not.toContain('Renew Light monthly'))

    expect.soft(findDialog('Choose a plan')).toBeUndefined()

    client.getSubscription.mockResolvedValue(READ_ONLY_ON_LIGHT)
    await vi.waitFor(() => expect.soft(wrapper.text()).toContain('Renew Light monthly'))

    expect.soft(findDialog('Choose a plan')).toBeUndefined()
  })

  it('renews a plan the server sells no more only through another plan', async () => {
    const { wrapper } = await render(READ_ONLY_ON_LIGHT, {}, (plans) =>
      plans.filter((plan) => plan.id !== 'light'),
    )

    expect.soft(getButtonNames(wrapper)).toStrictEqual(['Choose another plan', 'I have a key'])
  })
  it('keeps the rows in place under the waiting layer while the payment page is being opened', async () => {
    const { wrapper, client, openExternal } = await render(READ_ONLY_ON_LIGHT)
    client.createCheckout.mockReturnValue(new Promise<string>(() => undefined))

    await findButton(wrapper, 'Renew Light monthly')?.trigger('click')
    await flushPromises()

    expect.soft(getRowNames(wrapper)).toStrictEqual(['Plan'])
    expect.soft(getContent(wrapper).attributes('inert')).toBeDefined()
    expect.soft(wrapper.get('[role="status"]').text()).toBe(
      'Finish the payment in your browser. This card updates by itself.',
    )
    await findCancel(wrapper)?.trigger('click')
    expect.soft(getContent(wrapper).attributes('inert')).toBeUndefined()
    expect.soft(openExternal).not.toHaveBeenCalled()
  })
  it('shows the rows of an active subscription in the order plan, renewal, storage', async () => {
    const { wrapper } = await render(ACTIVE_ON_LIGHT)

    expect.soft(getRowNames(wrapper)).toStrictEqual(['Plan', 'Renews', 'Storage'])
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
    expect.soft(wrapper.text()).toContain(
      'Sync your vaults between your devices. Notes and files are encrypted on your devices before they leave them.',
    )

    answer = createResponse({ phase: 'none' })
    await vi.waitFor(() => expect.soft(findLink(wrapper, 'Choose a plan')).toBeDefined())

    expect.soft(wrapper.text()).not.toContain('Create an identity')
  })

  it('says the server is not available and opens the settings from the card', async () => {
    const client = createClient(() =>
      Promise.reject(
        Object.assign(new ReportedError('Could not reach the account server'), {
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

    expect.soft(wrapper.text()).toContain('The account server is not available.')
    expect.soft(wrapper.text()).not.toContain('30 seconds')
    await wrapper
      .findAll('button')
      .find((one) => one.text() === 'Open the settings')
      ?.trigger('click')
    expect.soft(openSettings).toHaveBeenCalledOnce()
  })

  it('offers every plan to choose by its name in Choose a plan when there is no subscription', async () => {
    const { wrapper } = await render(createResponse({ phase: 'none' }))

    const dialog = await openBuyDialog(wrapper)

    expect.soft(
      Array.from(dialog?.querySelectorAll('.plan-tile') ?? []).map((one) =>
        one.getAttribute('aria-label'),
      ),
    ).toStrictEqual(['Basic', 'Light', 'Plus'])
    expect.soft(findHeaderAction(wrapper, 'Change plan').exists()).toBe(false)
  })

  it('lists every plan in Change plan, the current one marked and not to choose, and none picked', async () => {
    const { wrapper } = await render(ACTIVE_ON_LIGHT)

    await openPlans(wrapper)

    expect.soft(getPlanChoices()).toStrictEqual(['Basic', 'Light', 'Plus'])
    const current = getPlanItems().filter((one) => one.disabled)
    expect.soft(current.map(getPlanName)).toStrictEqual(['Light'])
    expect.soft(current[0]?.textContent).toContain('Current plan')
    expect.soft(
      getPlanItems().filter((one) => one.getAttribute('aria-checked') === 'true'),
    ).toStrictEqual([])
  })
  it('offers the same plan with the other period and starts on the period of a yearly plan', async () => {
    const { wrapper } = await render(createResponse({ ...ACTIVE_ON_LIGHT, plan: 'light-yearly' }))

    await openPlans(wrapper)

    expect.soft(getRow(wrapper, 'Plan')).toContain('Light, $8 / month, billed yearly')
    expect.soft(getPlanItems().find((one) => one.disabled)?.textContent).toContain('$96')
    await choosePeriod(findChangeDialog() ?? document.body, 'Monthly')
    expect.soft(getPlanItems().filter((one) => one.disabled)).toStrictEqual([])
    getPlanItems()
      .find((one) => getPlanName(one) === 'Light')
      ?.click()
    await flushPromises()
    await clickIn(findChangeDialog() ?? undefined, 'Change plan')
    expect.soft(findSwitchDialog()?.querySelector('h2')?.textContent).toBe('Switch to Light monthly?')
    expect.soft(getSwitchFacts()).toContain(
      'Next invoice — The adjustment will be applied to your next invoice',
    )
  })
  it('discards a plan chosen on the previous server before confirming a switch', async () => {
    const client = createClient(() => Promise.resolve(ACTIVE_ON_LIGHT))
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
    await choosePlan(wrapper, 'Plus')
    expect.soft(findSwitchDialog()).not.toBeNull()
    notify('https://other.example')
    await flushPromises()
    expect.soft(findSwitchDialog()).toBeNull()
    expect.soft(findChangeDialog()).toBeNull()
    expect.soft(client.changePlan).not.toHaveBeenCalled()
  })

  it('asks before it changes the plan, with the plan now, the new plan, when the adjustment applies', async () => {
    const { wrapper, client } = await render(ACTIVE_ON_LIGHT)

    await choosePlan(wrapper, 'Plus', 'Yearly')

    expect.soft(findChangeDialog()).toBeNull()
    expect.soft(findSwitchDialog()?.querySelector('h2')?.textContent).toBe('Switch to Plus yearly?')
    expect.soft(getSwitchFacts()).toStrictEqual([
      'Now — Light, $10 / month',
      'New plan — Plus, $12 / month, billed $144 yearly',
      'Charged now — The difference for the rest of this period, to the card on file',
    ])
    expect.soft(client.changePlan).not.toHaveBeenCalled()
    expect.soft(getRow(wrapper, 'Plan')).toContain('Light,')
  })

  it('omits the adjustment when the server provides no timing', async () => {
    const { wrapper } = await render(ACTIVE_ON_LIGHT)
    await choosePlan(wrapper, 'Basic')
    expect.soft(getSwitchFacts()).toStrictEqual([
      'Now — Light, $10 / month',
      'New plan — Basic, $5 / month',
    ])
  })

  it('keeps the plan and asks the server nothing when the switch is cancelled', async () => {
    const { wrapper, client } = await render(ACTIVE_ON_LIGHT)
    await choosePlan(wrapper, 'Plus')

    await answerSwitch('Cancel')

    expect.soft(findSwitchDialog()).toBeNull()
    expect.soft(client.changePlan).not.toHaveBeenCalled()
    expect.soft(getRow(wrapper, 'Plan')).toContain('Light,')
  })

  it('does not ask to switch to the current plan', async () => {
    const { wrapper } = await render(ACTIVE_ON_LIGHT)

    await choosePlan(wrapper, 'Light')

    expect.soft(findSwitchDialog()).toBeNull()
  })

  it('unlinks a member’s key and renders the entitlement returned by the server', async () => {
    const { wrapper, client, openExternal } = await render({
      ...ACTIVE_ON_LIGHT,
      role: 'member',
      actions: ['unlink'],
    })
    expect.soft(getRow(wrapper, 'Billing')).toContain('Paid and managed by the owner of the license key')
    await chooseMenuItem(wrapper, 'Unlink key')
    expect.soft(findSwitchDialog()?.querySelector('h2')?.textContent).toBe('Unlink the key?')
    expect.soft(findSwitchDialog()?.textContent).toContain(
      'This key stops paying for Numen Sync on your account. Then the vaults in the cloud can only be read; the cloud deletes them 60 days later unless you add a plan or a key.',
    )
    expect.soft(findSwitchDialog()?.textContent).toContain('The key stays valid: you can link it again.')
    expect.soft(client.unlinkSubscription).not.toHaveBeenCalled()
    await answerSwitch('Unlink key')
    expect.soft(client.unlinkSubscription).toHaveBeenCalledOnce()
    expect.soft(findLink(wrapper, 'I have a key')).toBeDefined()
    expect.soft(wrapper.text()).not.toContain('Paid and managed by the owner of the license key')
    expect.soft(openExternal).not.toHaveBeenCalled()
  })

  it('shows who pays, the plan, until when it is active and the space of a subscription paid by a key', async () => {
    const { wrapper } = await render({ ...ACTIVE_ON_LIGHT, role: 'member', actions: ['unlink'] })

    expect.soft(getRowNames(wrapper)).toStrictEqual(['Billing', 'Plan', 'Active until', 'Storage'])
    expect.soft(getRow(wrapper, 'Active until')).toContain('December 23, 2026')
  })
  it('does not unlink the key when the person cancels the question', async () => {
    const { wrapper, client } = await render({
      ...ACTIVE_ON_LIGHT,
      role: 'member',
      actions: ['unlink'],
    })
    await toggleMenu(wrapper)
    findMenuItem('Unlink key')?.click()
    await flushPromises()

    await answerSwitch('Cancel')

    expect.soft(findSwitchDialog()).toBeNull()
    expect.soft(client.unlinkSubscription).not.toHaveBeenCalled()
    expect.soft(getRow(wrapper, 'Billing')).toContain('Paid and managed by the owner of the license key')
  })

  it('keeps the entitlement and reports the error if unlink fails', async () => {
    const { wrapper, client } = await render({
      ...ACTIVE_ON_LIGHT,
      role: 'member',
      actions: ['unlink'],
    })
    client.unlinkSubscription.mockRejectedValueOnce(new ReportedError('Could not unlink the key'))
    await toggleMenu(wrapper)
    findMenuItem('Unlink key')?.click()
    await flushPromises()
    await answerSwitch('Unlink key')
    expect.soft(wrapper.get('[role="alert"]').text()).toContain('Could not unlink the key')
    expect.soft(await hasMenuItem(wrapper, 'Unlink key')).toBe(true)
  })

  it('shows no subscription actions when the server sends none', async () => {
    const { wrapper } = await render({ ...ACTIVE_ON_LIGHT, actions: undefined })
    expect.soft(wrapper.find('button[aria-label="More actions"]').exists()).toBe(false)
  })
  it('offers only Unlink key of the plan actions when the owner of the key pays', async () => {
    const { wrapper } = await render({
      ...ACTIVE_ON_LIGHT,
      role: 'member',
      actions: ['changePlan', 'openBillingPortal', 'unlink'],
    })
    expect.soft(findHeaderAction(wrapper, 'Change plan').exists()).toBe(false)
    expect.soft(findHeaderAction(wrapper, 'Manage subscription').exists()).toBe(false)
    await toggleMenu(wrapper)
    expect.soft(findMenuItem('Unlink key')).toBeDefined()
  })
  it('changes the plan once the switch is confirmed, without opening a browser', async () => {
    const { wrapper, client, openExternal } = await render(ACTIVE_ON_LIGHT)

    await changePlanTo(wrapper, 'Plus')

    expect.soft(client.changePlan).toHaveBeenCalledExactlyOnceWith('plus', expect.any(String))
    expect.soft(openExternal).not.toHaveBeenCalled()
    expect.soft(getRow(wrapper, 'Plan')).toContain('Plus, $15 / month, billed monthly')
    expect.soft(findSwitchDialog()).toBeNull()
    expect.soft(findHeaderAction(wrapper, 'Change plan').exists()).toBe(true)
  })

  it('covers the card with a spinner while the server changes the plan', async () => {
    const { wrapper, client } = await render(ACTIVE_ON_LIGHT)
    let answer!: (response: SubscriptionResponse) => void
    client.changePlan.mockReturnValue(new Promise((resolve) => (answer = resolve)))

    await changePlanTo(wrapper, 'Plus')

    expect.soft(findChangeDialog()).toBeNull()
    expect.soft(wrapper.get('[role="status"]').text()).toBe('Changing the plan…')
    expect.soft(getContent(wrapper).attributes('inert')).toBeDefined()
    answer(createResponse({ ...ACTIVE_ON_LIGHT, plan: 'plus', quotaBytes: quotaOf('plus') }))
    await flushPromises()
    expect.soft(wrapper.find('[role="status"]').exists()).toBe(false)
    expect.soft(getRow(wrapper, 'Plan')).toContain('Plus')
  })

  it('takes the spinner away and shows the problem when the change fails', async () => {
    const { wrapper, client } = await render(ACTIVE_ON_LIGHT)
    client.changePlan.mockRejectedValue(new ReportedError('The payment provider failed'))

    await changePlanTo(wrapper, 'Plus')

    expect.soft(wrapper.find('[role="status"]').exists()).toBe(false)
    expect.soft(wrapper.get('[role="alert"]').text()).toContain('The payment provider failed')
  })
  it('shows the problem of a refused change and keeps the plan', async () => {
    const { wrapper, client } = await render(ACTIVE_ON_LIGHT)
    client.changePlan.mockRejectedValue(
      Object.assign(new ReportedError('Could not reach the account server'), {
        code: 'unavailable',
      }),
    )

    await changePlanTo(wrapper, 'Plus')

    expect.soft(wrapper.find('[role="alert"]').text()).toContain('Could not reach the account server')
    expect.soft(getRow(wrapper, 'Plan')).toContain('Light, $10 / month')
  })

  it('shows why the server refused the change when the subscription reads the same', async () => {
    const { wrapper, client } = await render(ACTIVE_ON_LIGHT)
    client.changePlan.mockRejectedValue(
      Object.assign(new ReportedError('the account has no active subscription to change'), {
        code: 'failed_precondition',
      }),
    )

    await changePlanTo(wrapper, 'Plus')

    expect.soft(wrapper.find('[role="alert"]').text()).toBe(
      'the account has no active subscription to change',
    )
    expect.soft(getRow(wrapper, 'Plan')).toContain('Light,')
  })

  it('shows the used space above the plan, says the cloud is full and offers a larger plan', async () => {
    const { wrapper } = await render(
      createResponse({
        ...ACTIVE_ON_LIGHT,
        plan: 'basic',
        quotaBytes: 10 * GIB,
        usedBytes: 20 * GIB,
      }),
    )

    expect.soft(getRow(wrapper, 'Storage')).toContain('20 GB of 10 GB')
    expect.soft(wrapper.get('[role="progressbar"]').attributes('aria-valuenow')).toBe('100')
    expect.soft(wrapper.text()).toContain(
      'Cloud storage is full: changes stay on this device. Move to a larger plan to keep syncing.',
    )
    await openPlans(wrapper)
    expect.soft(
      getPlanItems()
        .filter((one) => !one.disabled)
        .map(getPlanName),
    ).toStrictEqual(['Light', 'Plus'])
  })

  it('does not say the cloud is full while there is room', async () => {
    const { wrapper } = await render(ACTIVE_ON_LIGHT)

    expect.soft(wrapper.text()).not.toContain('Cloud storage is full')
  })

  it('shows only the size of a plan the client does not know', async () => {
    const { wrapper } = await render(
      createResponse({ ...ACTIVE_ON_LIGHT, plan: 'gold', quotaBytes: 50 * GIB }),
    )

    expect.soft(wrapper.text()).toContain('50 GB')
    expect.soft(wrapper.text()).not.toContain('gold')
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

describe('SubscriptionCard license key', () => {
  it('opens the key dialog with an empty field from I have a key while there is no subscription', async () => {
    const { wrapper } = await render(createResponse({ phase: 'none' }))

    const dialog = await openKeyDialog(wrapper)

    expect.soft(dialog?.querySelector('label')?.textContent).toBe('License key')
    expect.soft(getKeyField()?.value).toBe('')
    expect.soft(
      Array.from(dialog?.querySelectorAll('button') ?? []).find(
        (one) => one.textContent.trim() === 'Link key',
      )?.disabled,
    ).toBe(true)
  })

  it('links the key typed in the dialog, closes it and shows the plan it brings', async () => {
    const { wrapper, client } = await render(createResponse({ phase: 'none' }))

    await linkKeyInDialog(wrapper, 'abcde-fghij')

    expect.soft(client.linkSubscription).toHaveBeenCalledExactlyOnceWith('ABCDEFGHIJ')
    expect.soft(getRow(wrapper, 'Plan')).toContain('Light,')
    expect.soft(findDialog('I have a key')).toBeUndefined()
    expect.soft(getLinkNames(wrapper)).toStrictEqual([])
  })

  it('says in the dialog why the server refused the key and keeps what was typed', async () => {
    const { wrapper, client } = await render(createResponse({ phase: 'none' }))
    client.linkSubscription.mockResolvedValue({
      subscription: createResponse({ phase: 'none' }),
      refusal: 'noSuchKey',
    })

    await linkKeyInDialog(wrapper, 'ABCDE')

    expect.soft(findDialog('I have a key')?.querySelector('[role="alert"]')?.textContent).toContain(
      'No subscription has this key.',
    )
    expect.soft(getKeyField()?.value).toBe('ABCDE')
  })

  it('opens the page about license keys from the key dialog', async () => {
    const { wrapper, openExternal } = await render(createResponse({ phase: 'none' }))

    await clickIn(await openKeyDialog(wrapper), 'About license keys')

    expect.soft(openExternal).toHaveBeenCalledExactlyOnceWith('https://docs.numen.md/subscribe-sync/')
  })

  it('opens the lost key page of the site from the key dialog', async () => {
    const { wrapper, openExternal } = await render(createResponse({ phase: 'none' }))

    await clickIn(await openKeyDialog(wrapper), 'Lost your key?')

    expect.soft(openExternal).toHaveBeenCalledExactlyOnceWith('https://numen.md/pro/key')
  })

  it('links a key from I have a key after the subscription ended', async () => {
    const { wrapper, client } = await render(ENDED)

    await findButton(wrapper, 'I have a key')?.trigger('click')
    await flushPromises()
    const field = getKeyField()
    if (field === null) throw new Error('no key field')
    field.value = 'abcde-fghij'
    field.dispatchEvent(new Event('input'))
    await flushPromises()
    await clickIn(findDialog('I have a key'), 'Link key')

    expect.soft(client.linkSubscription).toHaveBeenCalledExactlyOnceWith('ABCDEFGHIJ')
    expect.soft(getRow(wrapper, 'Plan')).toContain('Light,')
    expect.soft(findDialog('I have a key')).toBeUndefined()
  })
  it('offers neither a plan nor a key, and says there is no subscription, where a purchase is not allowed', async () => {
    const { wrapper } = await render(createResponse({ phase: 'none' }), { isPurchaseBlocked: true })

    expect.soft(wrapper.find('input').exists()).toBe(false)
    expect.soft(getLinkNames(wrapper)).toStrictEqual([])
    expect.soft(wrapper.text()).toContain('This identity has no subscription.')
    expect.soft(wrapper.text()).not.toContain('Change the plan any time.')
  })
})

describe('SubscriptionCard cancellation and portal', () => {
  it('says that a canceled subscription will not renew and when it ends', async () => {
    const { wrapper } = await render(
      createResponse({ ...ACTIVE_ON_LIGHT, isCanceled: true, periodEndAt: '2027-12-10T09:46:37Z' }),
    )

    expect.soft(wrapper.get('.subscription__badge').text()).toBe('Won’t renew')
    expect.soft(getRow(wrapper, 'Ends')).toContain('December 10, 2027. Nothing more is charged.')
    expect.soft(wrapper.text()).not.toContain('Renews')
  })

  it('renews a canceled subscription with Renew when the server allows it', async () => {
    const canceled = { ...ACTIVE_ON_LIGHT, isCanceled: true, actions: ['resume' as const] }
    const { wrapper, client } = await render(createResponse(canceled))
    client.resumeSubscription.mockResolvedValue(ACTIVE_ON_LIGHT)

    await findButton(wrapper, 'Renew')?.trigger('click')
    await flushPromises()

    expect.soft(client.resumeSubscription).toHaveBeenCalledOnce()
    expect.soft(wrapper.find('.subscription__badge').exists()).toBe(false)
    expect.soft(getRow(wrapper, 'Renews')).toContain('December 23, 2026')
  })

  it('renews a canceled subscription the server cannot resume through the payment page of the same plan', async () => {
    const { wrapper, client, openExternal } = await render(
      createResponse({ ...ACTIVE_ON_LIGHT, isCanceled: true }),
    )

    await findButton(wrapper, 'Renew')?.trigger('click')
    await flushPromises()

    expect.soft(client.resumeSubscription).not.toHaveBeenCalled()
    expect.soft(client.createCheckout).toHaveBeenCalledExactlyOnceWith('light', expect.any(String))
    expect.soft(openExternal).toHaveBeenCalledExactlyOnceWith(CHECKOUT_URL)
    expect.soft(wrapper.get('[role="status"]').text()).toBe(
      'Finish the payment in your browser. This card updates by itself.',
    )
    expect.soft(getContent(wrapper).attributes('inert')).toBeDefined()
  })

  it('offers no Renew for a canceled subscription the server cannot resume when its plan is not sold', async () => {
    const { wrapper } = await render(
      createResponse({ ...ACTIVE_ON_LIGHT, isCanceled: true }),
      {},
      (plans) => plans.filter((plan) => plan.id !== 'light'),
    )

    expect.soft(getButtonNames(wrapper)).toStrictEqual([])
  })

  it('offers no Renew for a canceled subscription the server cannot resume where purchases are blocked', async () => {
    const { wrapper } = await render(createResponse({ ...ACTIVE_ON_LIGHT, isCanceled: true }), {
      isPurchaseBlocked: true,
    })

    expect.soft(getButtonNames(wrapper)).toStrictEqual([])
  })

  it('opens the portal in the browser with Manage subscription of the header', async () => {
    const { wrapper, openExternal } = await render(ACTIVE_ON_LIGHT)

    await pressHeaderAction(wrapper, 'Manage subscription')

    expect.soft(openExternal).toHaveBeenCalledExactlyOnceWith(PORTAL_URL)
  })
  it('offers no portal to an identity without a subscription', async () => {
    const { wrapper } = await render(createResponse())

    expect.soft(findHeaderAction(wrapper, 'Manage subscription').exists()).toBe(false)
  })
})

const GOOGLE_PLAY_ON_LIGHT = createResponse({
  ...ACTIVE_ON_LIGHT,
  store: 'googlePlay',
  actions: [],
})

const PAYMENT_FAILED_IN_GRACE = {
  phase: 'grace',
  isPaymentFailed: true,
  periodEndAt: '2026-11-20T12:00:00Z',
  writesEndAt: '2026-11-27T12:00:00Z',
} as const

const READ_ONLY_PAYMENT_FAILED_TEXT =
  'The payment did not go through. Changes stay on this device. The cloud deletes your synced vaults on January 12, 2027.'

const getBadges = (wrapper: VueWrapper): string[] =>
  wrapper.findAll('.subscription__badge').map((one) => one.text())

const getOfferedButtons = (wrapper: VueWrapper): string[] =>
  wrapper
    .findAll('button')
    .map((one) => one.attributes('aria-label') ?? one.text())
    .filter((name) => name !== 'More actions')

describe('SubscriptionCard of a subscription bought in Google Play', () => {
  it('says where an active subscription is managed and offers nothing', async () => {
    const { wrapper } = await render(GOOGLE_PLAY_ON_LIGHT)

    expect.soft(getBadges(wrapper)).toStrictEqual([])
    expect.soft(getRowNames(wrapper)).toStrictEqual(['Billing', 'Plan', 'Renews', 'Storage'])
    expect.soft(getRow(wrapper, 'Billing')).toContain('Managed in Google Play')
    expect.soft(getRow(wrapper, 'Plan')).toBe('PlanLight, billed monthly')
    expect.soft(getOfferedButtons(wrapper)).toStrictEqual([])
  })

  it('says a canceled subscription will not renew and does not sell it again', async () => {
    const { wrapper } = await render({ ...GOOGLE_PLAY_ON_LIGHT, isCanceled: true })

    expect.soft(getBadges(wrapper)).toStrictEqual(['Won’t renew'])
    expect.soft(getRowNames(wrapper)).toStrictEqual(['Billing', 'Plan', 'Ends', 'Storage'])
    expect.soft(getRow(wrapper, 'Billing')).toContain('Managed in Google Play')
    expect.soft(getOfferedButtons(wrapper)).toStrictEqual([])
  })

  it('says the payment failed and until when changes sync, and offers nothing', async () => {
    const { wrapper } = await render({ ...GOOGLE_PLAY_ON_LIGHT, ...PAYMENT_FAILED_IN_GRACE })

    expect.soft(getBadges(wrapper)).toStrictEqual([])
    expect.soft(wrapper.get('.subscription__note').text()).toBe(
      'The payment did not go through. Changes keep syncing until November 27, 2026; update the payment method in Google Play to keep syncing.',
    )
    expect.soft(getRowNames(wrapper)).toStrictEqual(['Billing', 'Plan', 'Storage'])
    expect.soft(getRow(wrapper, 'Billing')).toContain('Managed in Google Play')
    expect.soft(getOfferedButtons(wrapper)).toStrictEqual([])
  })

  it('says the vaults can only be read while the payment failed, and offers nothing', async () => {
    const { wrapper } = await render({
      ...READ_ONLY_ON_LIGHT,
      store: 'googlePlay',
      isPaymentFailed: true,
    })

    expect.soft(getBadges(wrapper)).toStrictEqual([])
    expect.soft(wrapper.get('.subscription__note').text()).toBe(READ_ONLY_PAYMENT_FAILED_TEXT)
    expect.soft(getRow(wrapper, 'Plan')).toBe('PlanLight, billed monthly')
    expect.soft(getRowNames(wrapper)).toStrictEqual(['Billing', 'Plan'])
    expect.soft(getRow(wrapper, 'Billing')).toContain('Managed in Google Play')
    expect.soft(getOfferedButtons(wrapper)).toStrictEqual([])
  })

  it('sells a plan after the subscription ended and no longer says where it was managed', async () => {
    const { wrapper } = await render({ ...READ_ONLY_ON_LIGHT, store: 'googlePlay' })

    expect.soft(getBadges(wrapper)).toStrictEqual([])
    expect.soft(wrapper.get('.subscription__note').text()).toBe(
      'Changes stay on this device. The cloud deletes your synced vaults on January 12, 2027.',
    )
    expect.soft(getRowNames(wrapper)).toStrictEqual(['Plan'])
    expect.soft(getRow(wrapper, 'Plan')).toBe('PlanLight, billed monthly — ended November 13, 2026')
    expect.soft(getOfferedButtons(wrapper)).toStrictEqual([
      'Renew Light monthly',
      'Choose another plan',
      'I have a key',
    ])
  })
})

describe('SubscriptionCard of a device that chooses the account server', () => {
  it.each([
    ['in grace', { ...GOOGLE_PLAY_ON_LIGHT, ...PAYMENT_FAILED_IN_GRACE }],
    ['read only', { ...READ_ONLY_ON_LIGHT, store: 'website' as const, isPaymentFailed: true }],
  ])(
    'closes the plans when the subscription turns out to be %s after a failed payment',
    async (_, response) => {
      const { wrapper, client } = await render(createResponse({ isChosen: false, phase: '' }))
      client.getSubscription.mockResolvedValue(response)

      await openBuyDialog(wrapper)

      expect.soft(findDialog('Choose a plan')).toBeUndefined()
      expect.soft(wrapper.get('.subscription__note').text()).toContain('The payment did not go through.')
      expect.soft(getRow(wrapper, 'Plan')).toContain('Light')
    },
  )
})

describe.each(['appStore', 'other'] as const)(
  'SubscriptionCard of a subscription of the store %s',
  (store) => {
    it.each([
      ['active', { ...ACTIVE_ON_LIGHT, actions: [] }],
      ['canceled', { ...ACTIVE_ON_LIGHT, actions: [], isCanceled: true }],
      ['in grace', { ...ACTIVE_ON_LIGHT, actions: [], ...PAYMENT_FAILED_IN_GRACE }],
      ['read only after a failed payment', { ...READ_ONLY_ON_LIGHT, isPaymentFailed: true }],
    ])('offers nothing and has no Billing row when it is %s', async (_, response) => {
      const { wrapper } = await render({ ...response, store })

      expect.soft(getOfferedButtons(wrapper)).toStrictEqual([])
      expect.soft(getRowNames(wrapper)).toContain('Plan')
      expect.soft(getRowNames(wrapper)).not.toContain('Billing')
    })
  },
)

describe('SubscriptionCard of a subscription bought on the website', () => {
  it('has no Billing row', async () => {
    const { wrapper } = await render({ ...ACTIVE_ON_LIGHT, store: 'website' })

    expect.soft(getRowNames(wrapper)).toStrictEqual(['Plan', 'Renews', 'Storage'])
  })

  it('offers only to update the payment method in grace', async () => {
    const { wrapper } = await render({
      ...ACTIVE_ON_LIGHT,
      ...PAYMENT_FAILED_IN_GRACE,
      store: 'website',
      actions: ['openBillingPortal'],
    })

    expect.soft(getButtonNames(wrapper)).toStrictEqual(['Update payment method'])
    expect.soft(getRowNames(wrapper)).toStrictEqual(['Plan', 'Storage'])
  })

  it('offers only to update the payment method when read only while the payment failed', async () => {
    const { wrapper, openExternal } = await render({
      ...READ_ONLY_ON_LIGHT,
      store: 'website',
      isPaymentFailed: true,
      actions: ['openBillingPortal'],
    })

    expect.soft(getButtonNames(wrapper)).toStrictEqual(['Update payment method'])
    expect.soft(wrapper.get('.subscription__note').text()).toBe(READ_ONLY_PAYMENT_FAILED_TEXT)
    expect.soft(getRowNames(wrapper)).toStrictEqual(['Plan'])
    expect.soft(getRow(wrapper, 'Plan')).toBe('PlanLight, $10 / month, billed monthly')
    await findButton(wrapper, 'Update payment method')?.trigger('click')
    await flushPromises()
    expect.soft(openExternal).toHaveBeenCalledExactlyOnceWith(PORTAL_URL)
  })

  it('offers no payment method to update when the server lists no portal', async () => {
    const { wrapper } = await render({
      ...READ_ONLY_ON_LIGHT,
      store: 'website',
      isPaymentFailed: true,
      actions: [],
    })

    expect.soft(getButtonNames(wrapper)).toStrictEqual([])
  })

  it('sells a plan and offers no payment method to update after the provider ended it', async () => {
    const { wrapper } = await render({
      ...READ_ONLY_ON_LIGHT,
      store: 'website',
      actions: ['openBillingPortal'],
    })

    expect.soft(getButtonNames(wrapper)).toStrictEqual([
      'Renew Light monthly',
      'Choose another plan',
      'I have a key',
    ])
  })
})
