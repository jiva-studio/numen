import { effectScope, h, type EffectScope } from 'vue'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { asValue, ReportedError, type PluginContext } from '@numen/plugin-sdk'
import { DeleteCloudDataDialog, useAccountData, type AccountClient } from '../account'
import type { SaveFile } from '../account/api/saveFile'
import { SubscriptionCard } from '../subscription'
import type { SubscriptionClient } from '../subscription/api/subscription'
import type { DeleteDialogProps } from '../types'

type SubscriptionResponse = Awaited<ReturnType<SubscriptionClient['getSubscription']>>

const ACCOUNT = '0123456789abcdef0123456789abcdef'
const EXPORT_DOCUMENT = '{"account":"0123456789abcdef0123456789abcdef","vaults":[]}'

const PLANS = [
  {
    id: 'light',
    name: 'Light',
    quotaBytes: 100 * 2 ** 30,
    priceCents: 1000,
    currency: 'USD',
    period: 'month' as const,
  },
]

const ACTIVE: SubscriptionResponse = {
  hasIdentity: true,
  isChosen: true,
  phase: 'active',
  role: 'owner',
  actions: ['changePlan', 'openBillingPortal'],
  periodEndAt: '2026-12-23T12:00:00Z',
  writesEndAt: '',
  deleteAt: '',
  plan: 'light',
  quotaBytes: 100 * 2 ** 30,
  usedBytes: 2 ** 30,
}

type AccountStateResponse = Awaited<ReturnType<AccountClient['getAccountState']>>

const createState = (patch: Partial<AccountStateResponse> = {}): AccountStateResponse => ({
  hasIdentity: true,
  account: ACCOUNT,
  isDeleted: false,
  ...patch,
})

const createAccountClient = (state: AccountStateResponse) => {
  const current = { ...state }
  return {
    current,
    getAccountState: vi.fn<AccountClient['getAccountState']>(() => Promise.resolve({ ...current })),
    deleteCloudData: vi.fn<AccountClient['deleteCloudData']>(() => {
      current.isDeleted = true
      return Promise.resolve()
    }),
    exportAccountData: vi.fn<AccountClient['exportAccountData']>(() =>
      Promise.resolve(EXPORT_DOCUMENT),
    ),
    getOrCreateIdentity: vi.fn<AccountClient['getOrCreateIdentity']>(() => Promise.resolve(true)),
    isBackedUp: vi.fn<AccountClient['isBackedUp']>(() => Promise.resolve(true)),
  }
}

const mounted: VueWrapper[] = []
const scopes: EffectScope[] = []

afterEach(() => {
  mounted.splice(0).forEach((one) => one.unmount())
  scopes.splice(0).forEach((one) => one.stop())
})

const render = async (state: AccountStateResponse, subscription = ACTIVE) => {
  const accountClient = createAccountClient(state)
  const answer = { current: subscription }
  const client = {
    getSubscription: vi.fn<SubscriptionClient['getSubscription']>(() =>
      Promise.resolve(answer.current),
    ),
    listPlans: vi.fn<SubscriptionClient['listPlans']>(() => Promise.resolve(PLANS)),
    changePlan: vi.fn<SubscriptionClient['changePlan']>(() => Promise.resolve(subscription)),
    createCheckout: vi.fn<SubscriptionClient['createCheckout']>(() => Promise.resolve('')),
    linkSubscription: vi.fn<SubscriptionClient['linkSubscription']>(() =>
      Promise.resolve({ subscription }),
    ),
    resumeSubscription: vi.fn<SubscriptionClient['resumeSubscription']>(),
    unlinkSubscription: vi.fn<SubscriptionClient['unlinkSubscription']>(() =>
      Promise.resolve(subscription),
    ),
    createPortalSession: vi.fn<SubscriptionClient['createPortalSession']>(() =>
      Promise.resolve(''),
    ),
  }
  const saveFile = vi.fn<SaveFile>(() => Promise.resolve('/home/me/Numen Sync identity data.json'))
  const openExternal = vi.fn<PluginContext['identity']['openExternal']>(() =>
    Promise.resolve(asValue(null)),
  )
  const scope = effectScope()
  scopes.push(scope)
  const accountData = scope.run(() => useAccountData({ client: accountClient, saveFile }))!
  const wrapper = mount(SubscriptionCard, {
    props: {
      client,
      accountData,
      openExternal,
      now: () => new Date('2026-11-23T12:00:00Z'),
    },
    slots: {
      'delete-dialog': (slotProps: DeleteDialogProps) => h(DeleteCloudDataDialog, slotProps),
    },
    attachTo: document.body,
  })
  mounted.push(wrapper)
  await flushPromises()
  return { wrapper, client, accountClient, saveFile, accountData, answer, openExternal }
}

const findButton = (text: string) =>
  Array.from(document.body.querySelectorAll('button')).find(
    (one) => (one.getAttribute('aria-label') ?? one.textContent?.trim()) === text,
  )

const press = async (text: string) => {
  findButton(text)?.click()
  await flushPromises()
}

const pressMenu = async (text: string) => {
  await press('More actions')
  await press(text)
}

const pressInDialog = async (text: string) => {
  Array.from(document.body.querySelectorAll('[role="alertdialog"] button'))
    .find((one) => one.textContent?.trim() === text)
    ?.dispatchEvent(new MouseEvent('click', { bubbles: true }))
  await flushPromises()
}

const getDialogText = (): string =>
  document.body.querySelector('[role="alertdialog"]')?.textContent ?? ''

describe('SubscriptionCard account actions', () => {
  it('offers to export the identity data and to delete the cloud data in the menu of the header', async () => {
    await render(createState())
    expect(findButton('Export identity data')).toBeUndefined()
    await press('More actions')

    expect(findButton('Export identity data')).toBeDefined()
    expect(findButton('Delete cloud data')).toBeDefined()
    expect(findButton('Delete identity')).toBeUndefined()
  })

  it('shows Change plan and Manage subscription in the header and the account actions in the menu', async () => {
    const { wrapper } = await render(createState())
    await press('More actions')

    const menu = Array.from(document.body.querySelectorAll('[role="menuitem"]')).map(
      (one) => one.textContent?.trim() ?? '',
    )
    expect(menu).toContain('Export identity data')
    expect(menu).not.toContain('Change plan')
    expect(menu).not.toContain('Manage subscription')
    expect(wrapper.find('.island-card__aside button[aria-label="Change plan"]').exists()).toBe(true)
    expect(
      wrapper.find('.island-card__aside button[aria-label="Manage subscription"]').exists(),
    ).toBe(true)
  })

  it('shows no account action on a card that has no account client', async () => {
    const wrapper = mount(SubscriptionCard, {
      props: {
        client: {
          getSubscription: () => Promise.resolve(ACTIVE),
          listPlans: () => Promise.resolve([]),
          changePlan: () => Promise.resolve(ACTIVE),
          createCheckout: () => Promise.resolve(''),
          linkSubscription: () => Promise.resolve({ subscription: ACTIVE }),
          unlinkSubscription: () => Promise.resolve(ACTIVE),
          resumeSubscription: () => Promise.resolve(ACTIVE),
          createPortalSession: () => Promise.resolve(''),
        },
        openExternal: () => Promise.resolve(asValue(null)),
      },
      attachTo: document.body,
    })
    mounted.push(wrapper)
    await flushPromises()

    await press('More actions')

    expect(findButton('Export identity data')).toBeUndefined()
    expect(findButton('Delete cloud data')).toBeUndefined()
  })

  it('says that the deletion cannot be undone, that notes stay and that the subscription is cancelled', async () => {
    await render(createState())

    await pressMenu('Delete cloud data')

    const text = getDialogText()
    expect(text).toContain('Delete cloud data')
    expect(text).toContain('They cannot be restored')
    expect(text).toContain('Your notes stay on your devices')
    expect(text).toContain('Your subscription is cancelled now')
  })

  it('does not mention a subscription to cancel when there is none', async () => {
    await render(createState(), {
      ...ACTIVE,
      role: undefined,
      actions: [],
      phase: 'none',
      plan: '',
      quotaBytes: 0,
    })

    await pressMenu('Delete cloud data')

    expect(getDialogText()).not.toContain('Your subscription is cancelled now')
  })

  it('explains that deletion releases a member’s key and the buyer keeps paying', async () => {
    await render(createState(), { ...ACTIVE, role: 'member', actions: ['unlink'] })
    await pressMenu('Delete cloud data')
    expect(getDialogText()).toContain('Your key is released')
    expect(getDialogText()).not.toContain('Your subscription is cancelled')
  })

  it('deletes the cloud data when the person confirms and shows that it is deleted', async () => {
    const { wrapper, accountClient } = await render(createState())
    await pressMenu('Delete cloud data')

    await pressInDialog('Delete cloud data')

    expect(accountClient.deleteCloudData).toHaveBeenCalledOnce()
    expect(document.body.querySelector('[role="alertdialog"]')).toBeNull()
    expect(wrapper.get('.subscription__badge').text()).toBe('Deleted')
    expect(wrapper.text()).toContain('The cloud data of this identity is deleted')
    expect(wrapper.text()).not.toContain('Restore')
  })

  it('does not delete when the person cancels the question', async () => {
    const { accountClient } = await render(createState())
    await pressMenu('Delete cloud data')

    await pressInDialog('Cancel')

    expect(accountClient.deleteCloudData).not.toHaveBeenCalled()
    expect(document.body.querySelector('[role="alertdialog"]')).toBeNull()
  })

  it('shows the deleted state of an identity whose cloud data this device deleted and stops reading the subscription', async () => {
    const { wrapper, client } = await render(createState({ isDeleted: true }))

    expect(wrapper.text()).toContain('The cloud data of this identity is deleted')
    expect(wrapper.text()).not.toContain('Delete cloud data')
    expect(client.getSubscription).not.toHaveBeenCalled()
  })

  it('saves the document the server sent under the name of the file', async () => {
    const { saveFile } = await render(createState())

    await pressMenu('Export identity data')

    expect(saveFile).toHaveBeenCalledWith('Numen Sync identity data.json', EXPORT_DOCUMENT)
  })

  it('says nothing when the person closes the save dialog', async () => {
    const { wrapper, saveFile } = await render(createState())
    saveFile.mockResolvedValueOnce(undefined)

    await pressMenu('Export identity data')

    expect(wrapper.find('[role="status"]').exists()).toBe(false)
    expect(wrapper.find('[role="alert"]').exists()).toBe(false)
  })

  it('disables the export item until the file is saved and shows nothing on success', async () => {
    const { wrapper, saveFile } = await render(createState())
    let finish: (path: string | undefined) => void = () => undefined
    const saved = new Promise<string | undefined>((done) => {
      finish = done
    })
    saveFile.mockReturnValueOnce(saved)

    await pressMenu('Export identity data')
    expect(wrapper.find('[role="status"]').exists()).toBe(false)

    finish('/home/me/a.json')
    await flushPromises()
    expect(wrapper.find('[role="status"]').exists()).toBe(false)
    expect(wrapper.find('[role="alert"]').exists()).toBe(false)
  })

  it('shows the reason under the card when the file cannot be saved', async () => {
    const { wrapper, saveFile } = await render(createState())
    saveFile.mockRejectedValueOnce(new ReportedError('Could not save the file: the disk is full'))

    await pressMenu('Export identity data')

    expect(wrapper.get('[role="alert"]').text()).toBe('Could not save the file: the disk is full')
  })

  it('shows the reason under the card when the export fails', async () => {
    const { wrapper, accountClient } = await render(createState())
    accountClient.exportAccountData.mockRejectedValueOnce(
      new ReportedError('Could not reach the server'),
    )

    await pressMenu('Export identity data')

    expect(wrapper.get('[role="alert"]').text()).toBe('Could not reach the server')
  })

  it('drops the plan of a deleted identity once the account data reads no identity', async () => {
    const { wrapper, accountClient, accountData, answer } = await render(createState())
    expect(wrapper.text()).toContain('1 GB of 100 GB')

    accountClient.current.hasIdentity = false
    answer.current = {
      ...ACTIVE,
      hasIdentity: false,
      phase: '',
      plan: '',
      role: undefined,
      actions: [],
    }
    await accountData.actions.load()
    await flushPromises()

    expect(wrapper.findAll('h3').map((one) => one.text())).toContain('No identity on this device')
    expect(wrapper.text()).not.toContain('1 GB of 100 GB')
  })

  const CANCELLED = 'Your subscription is cancelled now and is not charged again.'
  const STILL_CHARGED =
    'The App Store goes on charging your subscription until you cancel it there.'
  const BUYER_PAYS = 'The buyer’s subscription continues.'
  const OUTCOMES = [CANCELLED, STILL_CHARGED, BUYER_PAYS]
  const CONFIRM_ONLY = ['Cancel', 'Delete cloud data']
  const WITH_STORE = ['Manage in the store', 'Cancel', 'Delete cloud data']

  const getDialogButtons = (): (string | undefined)[] =>
    Array.from(document.body.querySelectorAll('[role="alertdialog"] button'))
      .filter((one) => !one.hasAttribute('aria-label'))
      .map((one) => one.textContent?.trim())

  it.each([
    ['website', 'owner', CANCELLED, CONFIRM_ONLY],
    ['googlePlay', 'owner', CANCELLED, CONFIRM_ONLY],
    ['appStore', 'owner', STILL_CHARGED, WITH_STORE],
    ['appStore', 'member', BUYER_PAYS, CONFIRM_ONLY],
  ] as const)(
    'says what the deletion does to a subscription of %s for its %s and deletes',
    async (store, role, outcome, buttons) => {
      const { accountClient } = await render(createState(), {
        ...ACTIVE,
        store,
        role,
        actions: [],
      })
      await pressMenu('Delete cloud data')

      const text = getDialogText()
      expect(OUTCOMES.filter((one) => text.includes(one))).toEqual([outcome])
      expect(getDialogButtons()).toEqual(buttons)
      await pressInDialog('Delete cloud data')
      expect(accountClient.deleteCloudData).toHaveBeenCalledOnce()
    },
  )

  it.each([
    ['a renewed one', { phase: 'active' }, STILL_CHARGED, WITH_STORE],
    ['one cancelled in the store', { phase: 'active', isCanceled: true }, CANCELLED, CONFIRM_ONLY],
    ['one in its grace period', { phase: 'grace' }, STILL_CHARGED, WITH_STORE],
    [
      'one with a failed payment in its grace period',
      { phase: 'grace', isPaymentFailed: true },
      STILL_CHARGED,
      WITH_STORE,
    ],
    [
      'one the store ended in its grace period',
      { phase: 'grace', isCanceled: true },
      CANCELLED,
      CONFIRM_ONLY,
    ],
    [
      'one on hold after a failed payment',
      { phase: 'readOnly', isPaymentFailed: true },
      STILL_CHARGED,
      WITH_STORE,
    ],
    ['an ended one', { phase: 'readOnly' }, CANCELLED, CONFIRM_ONLY],
  ] as const)(
    'says that the App Store goes on charging only when it charges again: %s',
    async (_name, state, outcome, buttons) => {
      await render(createState(), { ...ACTIVE, store: 'appStore', actions: [], ...state })
      await pressMenu('Delete cloud data')

      const text = getDialogText()
      expect(OUTCOMES.filter((one) => text.includes(one))).toEqual([outcome])
      expect(getDialogButtons()).toEqual(buttons)
    },
  )

  it('opens the subscriptions of the App Store and keeps the question open', async () => {
    const { accountClient, openExternal } = await render(createState(), {
      ...ACTIVE,
      store: 'appStore',
      actions: [],
    })
    await pressMenu('Delete cloud data')

    await pressInDialog('Manage in the store')

    expect(openExternal.mock.calls).toEqual([['https://apps.apple.com/account/subscriptions']])
    expect(getDialogText()).toContain(STILL_CHARGED)
    expect(accountClient.deleteCloudData).not.toHaveBeenCalled()
  })
})
