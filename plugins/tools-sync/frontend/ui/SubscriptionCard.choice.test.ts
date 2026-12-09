import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { asValue, ReportedError, type PluginContext } from '@numen/plugin-sdk'
import type { AccountClient } from '../api/account'
import type { SaveFile } from '../api/saveFile'
import type { SubscriptionClient } from '../api/subscription'
import SubscriptionCard from './SubscriptionCard.vue'

type SubscriptionResponse = Awaited<ReturnType<SubscriptionClient['getSubscription']>>

const GIB = 2 ** 30
const PLANS = [10, 100, 250].map((gigabytes, index) => ({
  id: `plan-${gigabytes}`,
  name: `${gigabytes} GB`,
  quotaBytes: gigabytes * GIB,
  priceCents: 500 * (index + 1),
  currency: 'USD',
  period: 'month' as const,
}))

/** The answer of a device with an identity that has not chosen Numen Sync: the server was not asked. */
const NOT_CHOSEN: SubscriptionResponse = {
  hasIdentity: true,
  isSyncChosen: false,
  phase: '',
  periodEndAt: '',
  writesEndAt: '',
  deleteAt: '',
  plan: '',
  quotaBytes: 0,
  usedBytes: 0,
}

const CHOSEN_WITHOUT_SUBSCRIPTION: SubscriptionResponse = {
  ...NOT_CHOSEN,
  isSyncChosen: true,
  phase: 'none',
}

const SERVER_AWAY = Object.assign(new ReportedError('Could not reach the sync server'), {
  code: 'unavailable',
})

const createClient = (answers: (() => Promise<SubscriptionResponse>)[]) => {
  let read = 0
  return {
    getSubscription: vi.fn<SubscriptionClient['getSubscription']>(() => {
      const answer = answers[Math.min(read, answers.length - 1)]
      read++
      return answer === undefined ? Promise.resolve(NOT_CHOSEN) : answer()
    }),
    listPlans: vi.fn<SubscriptionClient['listPlans']>(() => Promise.resolve(PLANS)),
    changePlan: vi.fn<SubscriptionClient['changePlan']>(() => Promise.resolve(NOT_CHOSEN)),
    createCheckout: vi.fn<SubscriptionClient['createCheckout']>(() => Promise.resolve('')),
    linkSubscription: vi.fn<SubscriptionClient['linkSubscription']>(() =>
      Promise.resolve({ subscription: NOT_CHOSEN }),
    ),
    unlinkSubscription: vi.fn<SubscriptionClient['unlinkSubscription']>(() =>
      Promise.resolve(NOT_CHOSEN),
    ),
    createPortalSession: vi.fn<SubscriptionClient['createPortalSession']>(() =>
      Promise.resolve(''),
    ),
  }
}

const createAccountClient = () => ({
  getAccountState: vi.fn<AccountClient['getAccountState']>(() =>
    Promise.resolve({ hasIdentity: true, account: '0123456789abcdef', isDeleted: false }),
  ),
  deleteCloudData: vi.fn<AccountClient['deleteCloudData']>(() => Promise.resolve()),
  exportAccountData: vi.fn<AccountClient['exportAccountData']>(() => Promise.resolve('{}')),
})

const mounted: VueWrapper[] = []

afterEach(() => {
  mounted.splice(0).forEach((one) => one.unmount())
})

const render = async (...answers: (() => Promise<SubscriptionResponse>)[]) => {
  const client = createClient(answers)
  const accountClient = createAccountClient()
  const wrapper = mount(SubscriptionCard, {
    props: {
      client,
      accountClient,
      saveFile: vi.fn<SaveFile>(() => Promise.resolve('/home/me/Numen Sync identity data.json')),
      openExternal: vi.fn<PluginContext['identity']['openExternal']>(() =>
        Promise.resolve(asValue(null)),
      ),
      now: () => new Date('2026-12-08T12:00:00Z'),
      refreshMs: { noIdentity: 60_000, ready: 60_000, unreachable: 60_000 },
    },
    attachTo: document.body,
  })
  mounted.push(wrapper)
  await flushPromises()
  return { wrapper, client }
}

const getLinkNames = (wrapper: VueWrapper): string[] =>
  wrapper.findAll('.sync-start__link').map((one) => one.text())

const findDialog = (name: string) =>
  Array.from(document.body.querySelectorAll<HTMLElement>('[role="dialog"]')).find(
    (one) => one.querySelector('h2')?.textContent === name,
  )

const openPlans = async (wrapper: VueWrapper) => {
  await wrapper
    .findAll('.sync-start__link')
    .find((one) => one.text() === 'Choose a plan')
    ?.trigger('click')
  await flushPromises()
}

const findTile = (size: string) =>
  document.body.querySelector<HTMLElement>(`.plan-tile[aria-label="${size}"]`)

const findButton = (text: string) =>
  Array.from(document.body.querySelectorAll('button')).find(
    (one) => (one.getAttribute('aria-label') ?? one.textContent?.trim()) === text,
  )

const hasAccountAction = async (text: string): Promise<boolean> => {
  findButton('More actions')?.click()
  await flushPromises()
  const isThere = findButton(text) !== undefined
  findButton('More actions')?.click()
  await flushPromises()
  return isThere
}

describe('SubscriptionCard before Numen Sync is chosen', () => {
  it('offers Choose a plan and I have a key and asks the server for no plans', async () => {
    const { wrapper, client } = await render(() => Promise.resolve(NOT_CHOSEN))

    expect(getLinkNames(wrapper)).toStrictEqual(['Choose a plan', 'I have a key'])
    expect(wrapper.text()).toContain('Sync your vaults between your devices')
    expect(client.listPlans).not.toHaveBeenCalled()
  })

  it('asks for the plans once when the person opens Choose a plan and shows them', async () => {
    const { wrapper, client } = await render(() => Promise.resolve(NOT_CHOSEN))

    await openPlans(wrapper)

    expect(client.listPlans).toHaveBeenCalledOnce()
    const dialog = findDialog('Choose a plan')
    expect(
      Array.from(dialog?.querySelectorAll('.plan-tile') ?? []).map((one) =>
        one.getAttribute('aria-label'),
      ),
    ).toStrictEqual(['10 GB', '100 GB', '250 GB'])
  })

  it('says in Choose a plan that the plans could not be loaded when the server is away', async () => {
    const { wrapper, client } = await render(() => Promise.resolve(NOT_CHOSEN))
    client.listPlans.mockRejectedValue(SERVER_AWAY)

    await openPlans(wrapper)

    expect(findDialog('Choose a plan')?.textContent ?? '').toContain(
      'The plans could not be loaded',
    )
  })

  it('reads the subscription again once the plans are opened and says the server is not available', async () => {
    const { wrapper, client } = await render(
      () => Promise.resolve(NOT_CHOSEN),
      () => Promise.reject(SERVER_AWAY),
    )
    client.listPlans.mockRejectedValue(SERVER_AWAY)

    await openPlans(wrapper)

    await vi.waitFor(() => {
      expect(client.getSubscription).toHaveBeenCalledTimes(2)
    })
    await flushPromises()
    expect(wrapper.text()).toContain('The sync server is not available.')
  })

  it('offers neither the export of the identity data nor the deletion of the cloud data', async () => {
    await render(() => Promise.resolve(NOT_CHOSEN))

    expect(await hasAccountAction('Export identity data')).toBe(false)
    expect(await hasAccountAction('Delete cloud data')).toBe(false)
  })
})

describe('SubscriptionCard once Numen Sync is chosen', () => {
  it('offers the export of the identity data and the deletion of the cloud data', async () => {
    await render(() => Promise.resolve(CHOSEN_WITHOUT_SUBSCRIPTION))

    expect(await hasAccountAction('Export identity data')).toBe(true)
    expect(await hasAccountAction('Delete cloud data')).toBe(true)
  })
})

describe('SubscriptionCard while Choose a plan is open', () => {
  it('keeps the plan the person picked when the server is away for a moment, and buys that plan', async () => {
    let answer = (): Promise<SubscriptionResponse> => Promise.resolve(NOT_CHOSEN)
    const client = createClient([() => answer()])
    const wrapper = mount(SubscriptionCard, {
      props: {
        client,
        openExternal: vi.fn<PluginContext['identity']['openExternal']>(() =>
          Promise.resolve(asValue(null)),
        ),
        refreshMs: { noIdentity: 20, ready: 20, unreachable: 20 },
      },
      attachTo: document.body,
    })
    mounted.push(wrapper)
    await flushPromises()
    answer = () => Promise.resolve(CHOSEN_WITHOUT_SUBSCRIPTION)
    await openPlans(wrapper)
    findTile('10 GB')?.click()
    await flushPromises()

    answer = () => Promise.reject(SERVER_AWAY)
    await vi.waitFor(() => {
      expect(wrapper.text()).toContain('The sync server is not available.')
    })
    answer = () => Promise.resolve(CHOSEN_WITHOUT_SUBSCRIPTION)
    await vi.waitFor(() => {
      expect(findTile('10 GB')?.getAttribute('aria-checked')).toBe('true')
    })
    findButton('Subscribe')?.click()
    await flushPromises()

    expect(client.createCheckout).toHaveBeenCalledExactlyOnceWith('plan-10')
  })
})

const ENDED: SubscriptionResponse = {
  ...CHOSEN_WITHOUT_SUBSCRIPTION,
  phase: 'readOnly',
  plan: 'plan-100',
  quotaBytes: 100 * GIB,
  periodEndAt: '2026-11-20T12:00:00Z',
  writesEndAt: '2026-11-27T12:00:00Z',
  deleteAt: '2027-01-26T12:00:00Z',
  actions: ['openBillingPortal'],
}

/**
 * Opens Choose a plan on a device that has not chosen Numen Sync and answers each read of the subscription by hand:
 * the choice is recorded and the next read answers with the subscription after it; a read asked before the choice
 * answers after it and clears the plans; the next read loads them again. Then picks 10 GB and subscribes.
 */
const buyThroughChoice = async (afterChoice: SubscriptionResponse) => {
  const reads: ((answer: SubscriptionResponse) => void)[] = []
  const client = createClient([])
  client.getSubscription.mockImplementation(
    () =>
      new Promise((resolve) => {
        reads.push(resolve)
      }),
  )
  const wrapper = mount(SubscriptionCard, {
    props: {
      client,
      openExternal: vi.fn<PluginContext['identity']['openExternal']>(() =>
        Promise.resolve(asValue(null)),
      ),
      refreshMs: { noIdentity: 10, ready: 10, unreachable: 10 },
    },
    attachTo: document.body,
  })
  mounted.push(wrapper)
  const answerRead = async (index: number, answer: SubscriptionResponse) => {
    await vi.waitFor(() => {
      expect(reads.length).toBeGreaterThan(index)
    })
    reads[index]?.(answer)
    await flushPromises()
  }
  const expectDialogOpen = () => {
    expect(findDialog('Choose a plan')).toBeDefined()
    expect(wrapper.find('.subscription__offer').exists()).toBe(false)
  }

  await answerRead(0, NOT_CHOSEN)
  await vi.waitFor(() => {
    expect(reads).toHaveLength(2)
  })
  await openPlans(wrapper)
  findTile('10 GB')?.click()
  await flushPromises()
  await answerRead(2, afterChoice)
  expectDialogOpen()
  await answerRead(1, NOT_CHOSEN)
  expectDialogOpen()
  await answerRead(3, afterChoice)
  await vi.waitFor(() => {
    expect(client.listPlans).toHaveBeenCalledTimes(2)
    expect(findTile('10 GB')).not.toBeNull()
  })
  expectDialogOpen()
  expect(findTile('10 GB')?.getAttribute('aria-checked')).toBe('true')
  findButton('Subscribe')?.click()
  await flushPromises()
  return client
}

describe('SubscriptionCard while Choose a plan records the choice of Numen Sync', () => {
  it('keeps the dialog and the picked plan when the plans load again on a new identity, and buys the plan picked', async () => {
    const client = await buyThroughChoice(CHOSEN_WITHOUT_SUBSCRIPTION)

    expect(client.createCheckout).toHaveBeenCalledExactlyOnceWith('plan-10')
  })

  it('keeps the dialog open when the choice reveals an ended subscription, and buys the plan picked', async () => {
    const client = await buyThroughChoice(ENDED)

    expect(client.createCheckout).toHaveBeenCalledExactlyOnceWith('plan-10')
  })
})
