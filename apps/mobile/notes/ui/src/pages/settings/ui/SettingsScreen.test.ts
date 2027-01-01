/**
 * The settings screen of the phone: the identity made, checked and restored with the answers a test gives, the
 * vault of the phone synced with a vault in the cloud, the subscription bought or switched, and a setting a plugin
 * declares written. The native half is the NumenCore plugin of Capacitor.
 */
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import type * as Capacitor from '@capacitor/core'
import { WIRE_ERROR_CODE } from '@numen/core-client'
import { createLostConnection } from '@numen/core-client/testing'
import { createRecoveryWordsApi } from '@/shared/api/recoveryWords'
import {
  COMPUTER_IDENTITY,
  COMPUTER_WORDS,
  OTHER_DEVICE,
  RECOVERY_WORDS,
  REMOVAL_FAILED,
  REMOVAL_HELD,
  REMOVAL_PENDING,
  createWireIdentity,
  type IdentityAnswer,
} from '@/shared/testing/identityWire'
import { PluginRefusal, waitForStream } from '@/shared/testing/pluginFetch'
import { PHONE_VAULT_ID, createStatusChange, createWireVault } from '@/shared/testing/syncWire'
import { COMPUTE_LIMIT } from '@/testing/home'
import { createSettingsPages } from '@/testing/settings/pages'
import { createSettingsPhone, createSubscription, type PhoneSetup } from '@/testing/settings/phone'
import { RECIPES_ID } from '@/testing/settings/phoneVaults'
import { createPlaySubscription } from '@/testing/settings/playSubscription'
import { readPlan } from '@/testing/settings/appScreen'
import SettingsScreen from './SettingsScreen.vue'

const numenCore = vi.hoisted(() => ({
  checkScreenLock: vi.fn(async () => undefined),
  shareText: vi.fn(async (_text: { text: string }) => undefined),
  copySensitiveText: vi.fn(async (_text: { text: string }) => undefined),
}))

vi.mock('@capacitor/core', async (importOriginal) => ({
  ...(await importOriginal<typeof Capacitor>()),
  registerPlugin: () => numenCore,
}))

const mounted: VueWrapper[] = []

async function openSettings(setup: PhoneSetup = {}, start: readonly string[] = []) {
  const phone = createSettingsPhone({ words: createRecoveryWordsApi(), ...setup })
  const stack = createSettingsPages(start)
  const screen = mount(SettingsScreen, {
    props: { apis: phone.apis, stack },
    attachTo: document.body,
  })
  mounted.push(screen)
  await flushPromises()
  return { ...phone, screen, stack }
}

const getButton = (name: string | RegExp): HTMLButtonElement => {
  const found = [...document.querySelectorAll<HTMLButtonElement>('button')].find((button) => {
    const text = button.getAttribute('aria-label') ?? button.textContent?.trim() ?? ''
    return typeof name === 'string' ? text === name : name.test(text)
  })
  if (!found) throw new Error(`no button ${String(name)}`)
  return found
}

async function tap(name: string | RegExp): Promise<void> {
  getButton(name).click()
  await flushPromises()
}

const getTitle = (screen: VueWrapper): string => screen.get('h1').text()

const getFailures = (screen: VueWrapper): unknown[] => (screen.emitted('failure') ?? []).flat()

const getAlerts = (screen: VueWrapper): string[] =>
  screen.findAll('[role="alert"]').map((alert) => alert.text())

async function writeCheckedWords(screen: VueWrapper, words: readonly string[]): Promise<void> {
  for (const field of screen.findAll('input')) {
    const position = Number((field.attributes('aria-label') ?? '').replace('Word ', ''))
    await field.setValue(words[position - 1] ?? '')
  }
}

const NOT_BACKED_UP = { identity: createWireIdentity({ isBackedUp: false }) }

function scriptCreate() {
  const getIdentity = vi.fn<IdentityAnswer<'getIdentity'>>(() => ({}))
  const createIdentity = vi.fn<IdentityAnswer<'createIdentity'>>(() => {
    getIdentity.mockReturnValue(NOT_BACKED_UP)
    return NOT_BACKED_UP
  })
  const confirmRecoveryWords = vi.fn<IdentityAnswer<'confirmRecoveryWords'>>(() => {
    getIdentity.mockReturnValue({ identity: createWireIdentity() })
    return {}
  })
  return { getIdentity, createIdentity, confirmRecoveryWords }
}

function scriptRestore(before: ReturnType<IdentityAnswer<'getIdentity'>>) {
  const getIdentity = vi.fn<IdentityAnswer<'getIdentity'>>(() => before)
  const startRestore = vi.fn<IdentityAnswer<'startRestore'>>(() => {
    getIdentity.mockReturnValue({ identity: createWireIdentity(COMPUTER_IDENTITY) })
    return {}
  })
  return { getIdentity, startRestore }
}

beforeEach(() => {
  numenCore.checkScreenLock.mockReset().mockResolvedValue(undefined)
  numenCore.shareText.mockReset().mockResolvedValue(undefined)
  numenCore.copySensitiveText.mockReset().mockResolvedValue(undefined)
})

afterEach(() => {
  for (const screen of mounted.splice(0)) screen.unmount()
  document.body.innerHTML = ''
})

describe('SettingsScreen', () => {
  it('goes back through the pages the person opened', async () => {
    const { screen, stack } = await openSettings({}, ['root', 'sync'])
    expect(getTitle(screen)).toBe('Sync')

    await tap('Back')
    expect(getTitle(screen)).toBe('Settings')
    expect(stack.depth.value).toBe(1)
    await tap('Back')
    expect(stack.depth.value).toBe(0)
  })

  it('names the identity and the plan of the subscription on its first page', async () => {
    const { screen } = await openSettings()

    expect(screen.get('[data-testid="settings-account"]').text()).toContain('3F2A … 84D1')
    expect(screen.get('[data-testid="settings-subscription"]').text()).toContain('Plus')
  })

  it('names the identity on its card with the short form of the fingerprint, and opens it', async () => {
    const { screen } = await openSettings()

    const card = screen.get('[data-testid="settings-account"]')
    expect(card.text()).toMatch(/^Identity\s*3F2A … 84D1$/)
    await card.trigger('click')

    expect(screen.get('.code-heading__code').text()).toContain('3F2A 91C0 7D4E 1B88')
  })

  it('offers to create an identity on its card when the phone has none', async () => {
    const { screen } = await openSettings({ hasIdentity: false })

    const card = screen.get('[data-testid="settings-account"]')
    expect(card.text()).toBe('Create identity')
    await card.trigger('click')

    expect(screen.find('[data-testid="create-identity"]').exists()).toBe(true)
    expect(screen.find('[data-testid="restore-from-words"]').exists()).toBe(true)
  })

  it('says there is no plan in place of an expired one on its first page', async () => {
    const { screen } = await openSettings({ subscription: createSubscription('readOnly') })

    const row = screen.get('[data-testid="settings-subscription"]').text()
    expect(row).toContain('No plan')
    expect(row).not.toContain('Plus')
  })

  it('lists the sections of the plugins on its first page once their settings are read', async () => {
    const { screen } = await openSettings()

    await vi.waitFor(async () => {
      await flushPromises()
      expect(screen.find('[data-testid="settings-plex"]').exists()).toBe(true)
      expect(screen.find('[data-testid="settings-agent"]').exists()).toBe(true)
    })
  })
})

describe('SettingsScreen with what does not work', () => {
  const ENDED = 'Changes stay on this device. The cloud deletes your synced vaults on 12/04/2027.'
  const THREE = {
    isBackedUp: false,
    subscription: createSubscription('readOnly'),
    health: [COMPUTE_LIMIT],
  }
  const readCards = (screen: VueWrapper): string[] =>
    screen.findAll('.status-card').map((card) => card.text())

  it('stacks every problem on its first page, the worst first', async () => {
    const { screen } = await openSettings(THREE)

    expect(readCards(screen)).toStrictEqual([
      expect.stringMatching(/^Subscription ended/),
      COMPUTE_LIMIT.text,
      expect.stringMatching(/^Back up your identity/),
    ])
    expect(readCards(screen)[0]).toContain(ENDED)
  })

  it('says the ended subscription in the same words on its page', async () => {
    const { screen } = await openSettings(THREE)

    await tap(/^Subscription ended/)

    expect(getTitle(screen)).toBe('Subscription')
    expect(readCards(screen)).toHaveLength(1)
    expect(readCards(screen)[0]).toMatch(/^Subscription ended/)
    expect(readCards(screen)[0]).toContain(ENDED)
  })

  it('has no button for a problem that no page solves', async () => {
    await openSettings(THREE)

    expect(() => getButton(COMPUTE_LIMIT.text)).toThrow('no button')
  })

  it('leaves out a problem the person dismissed', async () => {
    const { screen } = await openSettings(THREE)

    await tap('Dismiss: Subscription ended')

    expect(screen.text()).not.toContain(ENDED)
    expect(screen.text()).toContain(COMPUTE_LIMIT.text)
  })
})

describe('SettingsScreen making an identity', () => {
  it('offers to create an identity or to restore one from words', async () => {
    const { screen } = await openSettings({ hasIdentity: false }, ['account'])

    expect(screen.find('[data-testid="create-identity"]').exists()).toBe(true)
    expect(screen.find('[data-testid="restore-from-words"]').exists()).toBe(true)
  })

  it('shows the new words, creates the identity once they are written down, and asks for three of them', async () => {
    const core = scriptCreate()
    const { screen } = await openSettings({ identity: core }, ['account'])
    await tap(/Create identity/)
    expect(screen.get('[data-testid="recovery-words"]').text()).toContain(RECOVERY_WORDS[0])
    expect(core.createIdentity).not.toHaveBeenCalled()

    await tap('Written down')

    expect(core.createIdentity.mock.calls.map(([sent]) => sent.words)).toEqual([
      [...RECOVERY_WORDS],
    ])
    expect(getTitle(screen)).toBe('Check the words')
    expect(screen.findAll('input')).toHaveLength(3)
  })

  it('shares and copies the new words from the foot of the page', async () => {
    await openSettings({ hasIdentity: false }, ['account'])
    await tap(/Create identity/)

    await tap('Save')
    await tap('Copy')

    expect(numenCore.shareText).toHaveBeenCalledWith({ text: expect.stringContaining('1. legal') })
    expect(numenCore.copySensitiveText).toHaveBeenCalledWith({
      text: expect.stringContaining('12. yellow'),
      label: 'Numen recovery words',
    })
  })

  it('makes the backup with the three right words and goes back to the identity', async () => {
    const core = scriptCreate()
    const { screen } = await openSettings({ identity: core }, ['account'])
    await tap(/Create identity/)
    await tap('Written down')

    await writeCheckedWords(screen, RECOVERY_WORDS)
    await tap('Continue')

    const answers = core.confirmRecoveryWords.mock.calls.map(([sent]) => sent.answers)
    expect(answers).toHaveLength(1)
    expect(answers[0]?.map(({ word }) => word)).toEqual(
      answers[0]?.map(({ position }) => RECOVERY_WORDS[position - 1]),
    )
    expect(getTitle(screen)).toBe('Account')
    expect(screen.text()).not.toContain('Recovery words')
  })

  it('restores the identity of the computer from its 12 words', async () => {
    const core = scriptRestore({})
    const { screen } = await openSettings({ identity: core }, ['account'])
    await tap(/Restore from words/)
    await screen.get('textarea').setValue(COMPUTER_WORDS.join(' '))
    await tap('Restore')
    await vi.waitFor(
      async () => {
        await flushPromises()
        expect(getTitle(screen)).toBe('Account')
      },
      { timeout: 5000 },
    )

    expect(core.startRestore.mock.calls.map(([sent]) => sent.words)).toEqual([[...COMPUTER_WORDS]])
    expect(screen.text()).toContain('5B8E 20D4')
  })

  it('replaces an identity without backup by the one of the computer once the person agrees', async () => {
    const core = scriptRestore(NOT_BACKED_UP)
    const { screen } = await openSettings({ identity: core }, ['account'])
    await tap(/Restore from words/)
    expect(document.body.textContent).toContain('Replace the identity of this device?')
    expect(getTitle(screen)).toBe('Account')

    await tap('Replace')
    await screen.get('textarea').setValue(COMPUTER_WORDS.join(' '))
    await tap('Restore')
    await vi.waitFor(
      async () => {
        await flushPromises()
        expect(getTitle(screen)).toBe('Account')
      },
      { timeout: 5000 },
    )

    expect(core.startRestore.mock.calls.map(([sent]) => sent.replaceUnsavedIdentity)).toEqual([
      true,
    ])
    expect(screen.text()).toContain('5B8E 20D4')
  })

  it('counts the words typed for a restore', async () => {
    const { screen } = await openSettings({ hasIdentity: false }, ['account'])
    await tap(/Restore from words/)

    await screen.get('textarea').setValue(COMPUTER_WORDS.slice(0, 11).join(' '))

    expect(screen.text()).toContain('11 of 12 words')
  })
})

describe('SettingsScreen with the devices of the identity', () => {
  async function openAccount(setup: PhoneSetup = {}) {
    const opened = await openSettings(setup, ['account'])
    await vi.waitFor(async () => {
      await flushPromises()
      expect(opened.screen.findAll('[data-testid="device"]')).toHaveLength(2)
    })
    return opened
  }

  it('shows the fingerprint of the identity in two lines of four groups', async () => {
    const { screen } = await openAccount()

    expect(screen.get('.code-heading__code').text()).toBe(
      '3F2A 91C0 7D4E 1B88\n5A60 C2F7 0E39 84D1',
    )
  })

  it('lists each device by its name and the first and the last group of its fingerprint alone', async () => {
    const { screen } = await openAccount()

    expect(screen.findAll('[data-testid="device"] .value-row__detail')).toHaveLength(0)

    expect(
      screen.findAll('[data-testid="device"]').map((row) => row.get('.value-row__value').text()),
    ).toEqual(['1234 … DEF0', '09B4 … F863'])
  })

  it('opens this phone in a sheet with its whole fingerprint in lines of four groups and no removal', async () => {
    await openAccount()

    await tap(/Pixel 8/)

    expect(document.body.querySelector('[data-testid="device-fingerprint"]')?.textContent).toBe(
      '1234 5678 9ABC DEF0\n1234 5678 9ABC DEF0',
    )
    expect(document.body.textContent).toContain('This device')
    expect(document.body.textContent).not.toContain('Remove')
  })

  it('removes the other device after the sheet asks, with its whole fingerprint', async () => {
    const addedAt = '2026-12-15T10:00:00Z'
    const phone = { name: 'Pixel 8', fingerprint: '1234 5678', addedAt, isThis: true }
    const other = { ...OTHER_DEVICE, addedAt }
    const listDevices = vi.fn<IdentityAnswer<'listDevices'>>(() => ({ devices: [phone, other] }))
    const revokeDevice = vi.fn<IdentityAnswer<'revokeDevice'>>(() => {
      listDevices.mockReturnValue({ devices: [phone, { ...other, removal: REMOVAL_PENDING }] })
      return {}
    })
    const { screen } = await openAccount({ identity: { listDevices, revokeDevice } })

    await tap(/MacBook Air/)
    expect(document.body.querySelector('[data-testid="device-fingerprint"]')?.textContent).toBe(
      '09B4 E71A 3C58 D0F2\n6A1E 94B7 2D0C F863',
    )
    expect(document.body.querySelector('[data-testid="device-linked"]')?.textContent).toMatch(/^Linked /)
    await tap('Remove')

    await vi.waitFor(async () => {
      await flushPromises()
      const row = screen.findAll('[data-testid="device"]')[1]
      expect(row?.find('[role="status"]').attributes('aria-label')).toBe('Removing')
      expect(row?.text()).not.toContain('Removing')
    })
    expect(revokeDevice.mock.calls.map(([sent]) => sent.fingerprint)).toEqual([
      OTHER_DEVICE.fingerprint,
    ])
  })

  it('offers the removal again on the row of a device whose removal failed', async () => {
    const addedAt = '2026-12-15T10:00:00Z'
    const phone = { name: 'Pixel 8', fingerprint: '1234 5678', addedAt, isThis: true }
    const failed = { ...OTHER_DEVICE, addedAt, removal: REMOVAL_FAILED, removalDetail: 'refused' }
    const revokeDevice = vi.fn<IdentityAnswer<'revokeDevice'>>(() => ({}))
    await openAccount({
      identity: { listDevices: () => ({ devices: [phone, failed] }), revokeDevice },
    })

    await tap(/MacBook Air/)
    await tap('Remove')

    await vi.waitFor(() => {
      expect(revokeDevice.mock.calls.map(([sent]) => sent.fingerprint)).toEqual([
        OTHER_DEVICE.fingerprint,
      ])
    })
  })

  it('shows the whole reason of a hold on the row, with no spinner', async () => {
    const addedAt = '2026-12-15T10:00:00Z'
    const phone = { name: 'Pixel 8', fingerprint: '1234 5678', addedAt, isThis: true }
    const held = { ...OTHER_DEVICE, addedAt, removal: REMOVAL_HELD }
    const { screen } = await openAccount({
      identity: { listDevices: () => ({ devices: [phone, held] }) },
    })

    const row = screen.findAll('[data-testid="device"]')[1]

    expect(row?.get('.value-row__detail--wrapped').text()).toBe(
      'To remove this device, turn on Numen Sync here, or remove it from a device where Numen Sync is on',
    )
    expect(row?.find('[role="status"]').exists()).toBe(false)
    expect(row?.element.tagName).toBe('DIV')
  })

  it('deletes the identity from the phone after the sheet asks and forgets its subscription', async () => {
    const getIdentity = vi.fn<IdentityAnswer<'getIdentity'>>(() => ({
      identity: createWireIdentity(),
    }))
    const deleteIdentity = vi.fn<IdentityAnswer<'deleteIdentity'>>(() => {
      getIdentity.mockReturnValue({})
      return {}
    })
    const { screen } = await openAccount({ identity: { getIdentity, deleteIdentity } })

    await tap(/Delete identity/)
    await tap('Delete')

    await vi.waitFor(async () => {
      await flushPromises()
      expect(deleteIdentity).toHaveBeenCalledTimes(1)
      expect(screen.find('[data-testid="create-identity"]').exists()).toBe(true)
    })
    await tap('Back')
    await flushPromises()
    expect(screen.get('[data-testid="settings-subscription"]').text()).not.toContain('Plus')
  })
})

describe('SettingsScreen with the cloud data of the identity', () => {
  async function openAccount(setup: PhoneSetup = {}) {
    const opened = await openSettings(setup, ['account'])
    await vi.waitFor(async () => {
      await flushPromises()
      expect(opened.screen.findAll('[data-testid="device"]')).toHaveLength(2)
    })
    return opened
  }

  const hasDeleteRow = (screen: VueWrapper): boolean =>
    screen.find('[data-testid="delete-cloud-data"]').exists()

  it('deletes the cloud data on the account server after the sheet asks and says it is deleted', async () => {
    const { screen, plugin } = await openAccount()

    await tap(/Delete cloud data/)
    expect(document.body.textContent).toContain(
      'The cloud copies of your vaults are deleted now. They cannot be restored.',
    )
    await tap('Delete')

    await vi.waitFor(async () => {
      await flushPromises()
      expect(plugin.getRequests('DeleteCloudData')).toHaveLength(1)
      expect(screen.text()).toContain(
        'The cloud data of this identity is deleted. Syncing is stopped.',
      )
    })
    expect(hasDeleteRow(screen)).toBe(false)
  })

  const CANCELLED = 'Your subscription is cancelled now and is not charged again.'
  const STILL_CHARGED =
    'The App Store goes on charging your subscription until you cancel it there.'
  const BUYER_PAYS = 'The buyer’s subscription continues.'
  const OUTCOMES = [CANCELLED, STILL_CHARGED, BUYER_PAYS]
  const CONFIRM_ONLY = ['Delete', 'Cancel']
  const WITH_STORE = ['Delete', 'Manage in the store', 'Cancel']

  const createBought = (store: string, role: string) => ({
    ...createSubscription('active'),
    store,
    role,
  })

  const getSheet = (): Element => {
    const sheet = document.querySelector('[role="dialog"]')
    if (!sheet) throw new Error('no sheet')
    return sheet
  }

  const getSheetButtons = (): string[] =>
    [...getSheet().querySelectorAll('button')].map((one) => one.textContent.trim())

  it.each([
    ['googlePlay', 'website', 'owner', CANCELLED, CONFIRM_ONLY],
    ['googlePlay', 'googlePlay', 'owner', CANCELLED, CONFIRM_ONLY],
    ['googlePlay', 'appStore', 'owner', STILL_CHARGED, CONFIRM_ONLY],
    ['googlePlay', 'appStore', 'member', BUYER_PAYS, CONFIRM_ONLY],
    ['appStore', 'website', 'owner', CANCELLED, CONFIRM_ONLY],
    ['appStore', 'googlePlay', 'owner', CANCELLED, CONFIRM_ONLY],
    ['appStore', 'appStore', 'owner', STILL_CHARGED, WITH_STORE],
    ['appStore', 'appStore', 'member', BUYER_PAYS, CONFIRM_ONLY],
  ] as const)(
    'says on a phone of %s what the deletion does to a subscription of %s for its %s',
    async (storeName, store, role, outcome, buttons) => {
      await openAccount({ storeName, subscription: createBought(store, role) })

      await tap(/Delete cloud data/)

      const text = getSheet().textContent
      expect(OUTCOMES.filter((one) => text.includes(one))).toEqual([outcome])
      expect(text).toContain('Your notes stay on your devices.')
      expect(getSheetButtons()).toEqual(buttons)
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
      await openAccount({
        storeName: 'appStore',
        subscription: { ...createBought('appStore', 'owner'), ...state },
      })

      await tap(/Delete cloud data/)

      const text = getSheet().textContent
      expect(OUTCOMES.filter((one) => text.includes(one))).toEqual([outcome])
      expect(getSheetButtons()).toEqual(buttons)
    },
  )

  it('opens the management of the store over the question and still deletes after it', async () => {
    const { opened, plugin } = await openAccount({
      storeName: 'appStore',
      subscription: createBought('appStore', 'owner'),
    })
    await tap(/Delete cloud data/)

    await tap('Manage in the store')

    expect(opened).toHaveLength(1)
    expect(opened[0]).toContain('https://example.com/subscriptions')
    expect(plugin.getRequests('DeleteCloudData')).toHaveLength(0)
    await tap('Delete')
    await vi.waitFor(() => {
      expect(plugin.getRequests('DeleteCloudData')).toHaveLength(1)
    })
  })

  it('asks nothing of the account server when the person cancels the sheet', async () => {
    const { screen, plugin } = await openAccount()

    await tap(/Delete cloud data/)
    await tap('Cancel')

    expect(plugin.getRequests('DeleteCloudData')).toHaveLength(0)
    expect(hasDeleteRow(screen)).toBe(true)
  })

  it('offers no deletion of the cloud data while the account server is not chosen on this phone', async () => {
    const { screen } = await openAccount({
      answers: { GetSubscription: { ...createSubscription('none'), isChosen: false } },
    })

    expect(hasDeleteRow(screen)).toBe(false)
  })

  it('says the cloud data is deleted, and offers no deletion, once this phone deleted it', async () => {
    const { screen } = await openAccount({
      answers: { GetAccountState: { hasIdentity: true, account: 'invented', isDeleted: true } },
    })

    expect(hasDeleteRow(screen)).toBe(false)
    expect(screen.text()).toContain(
      'The cloud data of this identity is deleted. Syncing is stopped.',
    )
  })

  it('keeps the deletion offered and reports why when the account server does not answer', async () => {
    const { screen } = await openAccount({
      answers: {
        DeleteCloudData: new PluginRefusal(
          'unavailable',
          'The account server is not available.',
          503,
        ),
      },
    })

    await tap(/Delete cloud data/)
    await tap('Delete')

    await vi.waitFor(async () => {
      await flushPromises()
      expect(getFailures(screen)).toEqual([
        { title: 'Cloud data not deleted', reason: 'The account server is not available' },
      ])
    })
    expect(getAlerts(screen)).toEqual([])
    expect(hasDeleteRow(screen)).toBe(true)
  })
})

describe('SettingsScreen when an action of the identity fails', () => {
  it('reports that a device was not removed, and keeps it listed', async () => {
    const { screen } = await openSettings(
      { identity: { revokeDevice: () => ({ error: WIRE_ERROR_CODE.REVOKE_RACED }) } },
      ['account'],
    )

    await tap(/MacBook Air/)
    await tap('Remove')

    expect(getFailures(screen)).toEqual([
      { title: 'MacBook Air not removed', reason: 'A device was just added, check the list' },
    ])
    expect(getAlerts(screen)).toEqual([])
    expect(screen.text()).toContain('MacBook Air')
  })

  it('reports that the identity was not deleted, and keeps it', async () => {
    const deleteIdentity = (): never => {
      throw createLostConnection('the core stopped')
    }
    const { screen } = await openSettings({ identity: { deleteIdentity } }, ['account'])

    await tap(/Delete identity/)
    await tap('Delete')

    expect(getFailures(screen)).toEqual([
      { title: 'Identity not deleted', reason: 'Numen is not responding' },
    ])
    expect(getAlerts(screen)).toEqual([])
    expect(screen.text()).toContain('MacBook Air')
  })

  it('reports that the identity was not created, and keeps the words on the page', async () => {
    const createIdentity = () => ({ error: WIRE_ERROR_CODE.KEY_STORE_FAILED })
    const { screen } = await openSettings({ hasIdentity: false, identity: { createIdentity } }, [
      'account',
    ])
    await tap(/Create identity/)

    await tap('Written down')

    expect(getTitle(screen)).toBe('Your recovery words')
    expect(getFailures(screen)).toEqual([
      { title: 'Identity not created', reason: 'The key was not saved, check the screen lock' },
    ])
    expect(getAlerts(screen)).toEqual([])
  })
})

describe('SettingsScreen with an identity without backup', () => {
  it('stacks the backup first and opens the kept words once the screen lock passed', async () => {
    const { screen } = await openSettings({ isBackedUp: false })
    expect(screen.text()).toContain('Back up your identity')

    await tap(/Back up your identity/)

    expect(getTitle(screen)).toBe('Recovery words')
    expect(screen.get('[data-testid="recovery-words"]').text()).toContain(RECOVERY_WORDS[11])
  })

  it('shows no word, reports why and stays on the page when the screen lock does not pass', async () => {
    numenCore.checkScreenLock.mockRejectedValue(new Error('Too many attempts'))
    const { screen } = await openSettings({ isBackedUp: false })
    const page = screen.text()

    await tap(/Back up your identity/)

    expect(screen.text()).toBe(page)
    expect(getAlerts(screen)).toEqual([])
    expect(getFailures(screen)).toEqual([
      { title: 'Recovery words not shown', reason: 'The screen lock did not pass' },
    ])
  })

  it('shows no problem on the Account page after Back from a check with wrong words', async () => {
    const { screen } = await openSettings({ isBackedUp: false }, ['account'])
    await tap(/Back up your identity/)
    await tap('Written down')
    await writeCheckedWords(
      screen,
      RECOVERY_WORDS.map(() => 'river'),
    )
    await tap('Continue')
    expect(getAlerts(screen)).toEqual(['Some words are not valid.'])

    await tap('Back')

    expect(getTitle(screen)).toBe('Account')
    expect(getAlerts(screen)).toEqual([])
  })
})

describe('SettingsScreen with an identity without backup that nothing depends on', () => {
  const UNUSED = {
    isBackedUp: false,
    subscription: createSubscription('none'),
    hasNoSyncedVault: true,
  }
  const hasWordsRow = (screen: VueWrapper): boolean =>
    screen.find('[data-testid="show-recovery-words"]').exists()

  it('does not ask for the backup', async () => {
    const { screen } = await openSettings(UNUSED)

    expect(screen.text()).not.toContain('Back up your identity')
  })

  it('opens the kept words from a row of the Account page', async () => {
    const { screen } = await openSettings(UNUSED, ['account'])

    await tap('Recovery words')

    expect(getTitle(screen)).toBe('Recovery words')
    expect(screen.get('[data-testid="recovery-words"]').text()).toContain(RECOVERY_WORDS[11])
  })

  it('asks for the backup in place of the row once a vault is synced', async () => {
    const { screen, plugin } = await openSettings(UNUSED, ['account'])
    expect(hasWordsRow(screen)).toBe(true)

    ;(await waitForStream(plugin)).send(
      createStatusChange({ vaults: [createWireVault({ id: PHONE_VAULT_ID, state: 'connected' })] }),
    )
    await flushPromises()

    expect(screen.text()).toContain('Back up your identity')
    expect(hasWordsRow(screen)).toBe(false)
  })

  it('has the row on the Account page once the person dismissed the problem', async () => {
    const { screen } = await openSettings({ isBackedUp: false }, ['account'])
    expect(hasWordsRow(screen)).toBe(false)

    await tap('Dismiss: Back up your identity')

    expect(hasWordsRow(screen)).toBe(true)
  })

  it('has no row for the words of an identity with a backup', async () => {
    const { screen } = await openSettings({ ...UNUSED, isBackedUp: true }, ['account'])

    expect(hasWordsRow(screen)).toBe(false)
  })
})

describe('SettingsScreen with the vaults', () => {
  async function nameNewVault(vaultName: string): Promise<void> {
    await tap('New vault')
    await typeName(vaultName)
    await tap(`Create vault “${vaultName}”`)
  }

  async function typeName(vaultName: string): Promise<void> {
    const name = document.body.querySelector<HTMLInputElement>(
      'input[placeholder="Enter a vault name"]',
    )
    if (!name) throw new Error('no name field')
    name.value = vaultName
    name.dispatchEvent(new Event('input'))
    await flushPromises()
  }

  /** Chooses the removal in the menu of the vault, then confirms it in the sheet that says what is lost. */
  async function confirmRemoval(): Promise<void> {
    await tap('Remove from this phone')
    await tap('Remove from this phone')
  }

  async function openVaults(setup: PhoneSetup = {}) {
    const opened = await openSettings(setup, ['vaults'])
    await vi.waitFor(async () => {
      await flushPromises()
      expect(opened.screen.find('[data-vault-name="Reading"]').exists()).toBe(true)
    })
    return opened
  }

  it('lists every vault of the phone with how it syncs, and the vaults in the cloud not on it', async () => {
    const { screen } = await openVaults()

    const phone = screen.findAll('[data-testid="phone-vault"]').map((row) => row.text())
    expect(phone).toEqual([
      expect.stringContaining('Garden'),
      expect.stringContaining('Recipes'),
      expect.stringContaining('Offline'),
    ])
    expect(
      screen
        .findAll('[data-testid="remote-vault"]')
        .map((row) => row.attributes('data-vault-name')),
    ).toEqual(['Work', 'Reading'])
  })

  it('says "Updating Sync key" only on the vault that waits for its key', async () => {
    const { screen, plugin } = await openVaults()

    ;(await waitForStream(plugin)).send(
      createStatusChange({
        phase: 'updatingKey',
        vaults: [
          createWireVault({ id: PHONE_VAULT_ID, state: 'connected', phase: 'updatingKey' }),
          createWireVault({ id: RECIPES_ID, state: 'connected', phase: 'conflict' }),
        ],
      }),
    )
    await flushPromises()

    expect(screen.get('[data-vault-name="Garden"]').text()).toContain('Updating Sync key')
    expect(screen.get('[data-vault-name="Recipes"]').text()).toContain('Needs attention')
  })

  it('shows a copy of a synced vault as a vault only on the phone, which can be deleted', async () => {
    const vaults = [
      createWireVault({ id: PHONE_VAULT_ID, state: 'connected' }),
      createWireVault({ id: RECIPES_ID, state: 'copy' }),
    ]
    const { screen, plugin } = await openVaults({ answers: { ListVaults: { vaults } } })

    ;(await waitForStream(plugin)).send(createStatusChange({ vaults }))
    await flushPromises()
    const recipes = screen.get('[data-vault-name="Recipes"]')
    await recipes.trigger('click')
    await flushPromises()

    expect(recipes.text()).toContain('Offline')
    expect(document.body.textContent).toContain('Delete vault')
    expect(document.body.textContent).not.toContain('Remove from this phone')
  })

  it('turns sync on for a vault of the phone after the sheet confirms it', async () => {
    const { screen, plugin } = await openVaults()

    await screen.get('[data-vault-name="Journal"]').trigger('click')
    await flushPromises()
    await tap('Turn on sync')

    expect(
      plugin.requests.filter((one) => one.method === 'ConnectVault').map((one) => one.body),
    ).toEqual([{ vaultId: 'vault-journal', mode: 'new' }])
  })

  it('reports that sync was not turned on, and leaves the vault only on the phone', async () => {
    const { screen } = await openVaults({
      answers: {
        ConnectVault: new PluginRefusal('unavailable', 'the sync server could not be reached', 503),
      },
    })

    await screen.get('[data-vault-name="Journal"]').trigger('click')
    await flushPromises()
    await tap('Turn on sync')

    expect(getFailures(screen)).toEqual([
      { title: 'Sync not turned on', reason: 'The sync server could not be reached' },
    ])
    expect(getAlerts(screen)).toEqual([])
    expect(screen.get('[data-vault-name="Journal"]').text()).toContain('Offline')
  })

  it('reports each step of getting, making and removing a vault that did not work', async () => {
    const { screen, apis } = await openVaults()
    const refuse = () => Promise.resolve({ ok: false as const, error: 'the phone is out of space' })
    Object.assign(apis.vaults, {
      createSyncedVault: refuse,
      createVault: refuse,
      removeVault: refuse,
    })

    await screen.get('[data-testid="remote-vault"][data-vault-name="Reading"]').trigger('click')
    await flushPromises()
    await tap('Turn on sync')
    await nameNewVault('Seeds')
    await screen.get('[data-testid="phone-vault"][data-vault-name="Recipes"]').trigger('click')
    await flushPromises()
    await confirmRemoval()

    const reason = 'The phone is out of space'
    await vi.waitFor(() =>
      expect(getFailures(screen)).toEqual([
        { title: 'Vault “Reading” not downloaded', reason },
        { title: 'Vault not created', reason },
        { title: 'Vault “Recipes” not removed', reason },
      ]),
    )
    expect(getAlerts(screen)).toEqual([])
  })

  it('reports the reason once when the vaults of the phone cannot be listed', async () => {
    const { apis } = createSettingsPhone()
    const screen = mount(SettingsScreen, {
      props: {
        apis: {
          ...apis,
          vaults: {
            ...apis.vaults,
            listVaults: () => Promise.resolve({ ok: false, error: 'the vault index is closed' }),
          },
        },
        stack: createSettingsPages(['vaults']),
      },
      attachTo: document.body,
    })
    mounted.push(screen)
    await flushPromises()

    expect(getAlerts(screen)).toEqual([])
    expect(getFailures(screen)).toEqual([{ title: 'The vault index is closed', reason: '' }])
  })

  it('gets a vault in the cloud onto the phone after the sheet confirms it', async () => {
    const { screen } = await openVaults()

    await screen.get('[data-testid="remote-vault"][data-vault-name="Reading"]').trigger('click')
    await flushPromises()
    await tap('Turn on sync')

    expect(screen.find('[data-testid="phone-vault"][data-vault-name="Reading"]').exists()).toBe(
      true,
    )
    expect(screen.find('[data-testid="remote-vault"][data-vault-name="Reading"]').exists()).toBe(
      false,
    )
  })

  it('removes a synced vault from the phone after the sheet asks, and offers it again in the cloud', async () => {
    const { screen } = await openVaults()

    await screen.get('[data-testid="phone-vault"][data-vault-name="Recipes"]').trigger('click')
    await flushPromises()
    await confirmRemoval()

    await vi.waitFor(async () => {
      await flushPromises()
      expect(screen.find('[data-testid="phone-vault"][data-vault-name="Recipes"]').exists()).toBe(
        false,
      )
    })
    expect(screen.find('[data-testid="remote-vault"][data-vault-name="Recipes"]').exists()).toBe(
      true,
    )
  })

  it('opens another vault of the phone before it removes the open one', async () => {
    const { screen, shown } = await openVaults()

    await screen.get('[data-testid="phone-vault"][data-vault-name="Garden"]').trigger('click')
    await flushPromises()
    await confirmRemoval()

    await vi.waitFor(async () => {
      await flushPromises()
      expect(shown.map((one) => one.name)).toEqual(['Recipes'])
    })
    expect(screen.find('[data-testid="phone-vault"][data-vault-name="Garden"]').exists()).toBe(
      false,
    )
  })

  it('makes a new synced vault under the name given at the foot of the page', async () => {
    const { screen, plugin } = await openVaults()

    await nameNewVault('Seeds')

    expect(
      plugin.requests.filter((one) => one.method === 'ConnectVault').map((one) => one.body),
    ).toEqual([{ vaultId: 'vault-seeds', mode: 'new' }])
    expect(screen.find('[data-testid="phone-vault"][data-vault-name="Seeds"]').exists()).toBe(true)
  })

  it('renames a vault under the name given at the foot of the page', async () => {
    const { screen, renamed } = await openVaults()

    await screen.get('[data-testid="phone-vault"][data-vault-name="Recipes"]').trigger('click')
    await flushPromises()
    await tap('Rename')
    await typeName('Cooking')
    await tap('Rename to “Cooking”')

    expect(renamed).toEqual([{ id: RECIPES_ID, name: 'Cooking' }])
    expect(screen.find('[data-testid="phone-vault"][data-vault-name="Cooking"]').exists()).toBe(true)
  })

  it('makes a vault only on a phone without an identity', async () => {
    const { screen, plugin } = await openSettings({ hasIdentity: false }, ['vaults'])

    await nameNewVault('Seeds')

    expect(screen.get('[data-vault-name="Seeds"]').text()).toContain('Offline')
    expect(plugin.requests.filter((one) => one.method === 'ConnectVault')).toEqual([])
  })

  it('counts the vaults of the phone and of the cloud on its first page', async () => {
    const { screen } = await openSettings()

    await vi.waitFor(() =>
      expect(screen.get('[data-testid="settings-vaults"]').text()).toContain('5'),
    )
  })
})

describe('SettingsScreen with the subscription', () => {
  it('offers no plan to choose with a subscription', async () => {
    const { screen } = await openSettings({ subscription: createSubscription('active') }, [
      'subscription',
    ])

    expect(screen.find('[data-testid="plan"]').exists()).toBe(false)
    expect(screen.text()).not.toContain('Change plan')
  })

  it('keeps the page of plans, which nothing opens, showing the prices of the period chosen', async () => {
    const { screen } = await openSettings({ subscription: createSubscription('none') }, [
      'subscription',
      'plans',
    ])
    expect(screen.text()).toContain('6,00 €per month')

    screen
      .get('[role="radio"][value="yearly"]')
      .element.dispatchEvent(new MouseEvent('click', { bubbles: true }))
    await flushPromises()

    expect(screen.text()).toContain('54,00 €per year')
    expect(screen.text()).not.toContain('6,00 €per month')
    expect(screen.text()).toContain('Save 25%')
  })

  it('says what each plan gives and its storage, and marks the current plan', async () => {
    const { screen } = await openSettings({ subscription: createPlaySubscription('active') }, [
      'subscription',
      'plans',
    ])
    const rows = screen.findAll('[data-testid="plan"]').map((row) => row.text())

    expect(rows).toHaveLength(4)
    expect(rows[0]).toContain('Light')
    expect(rows[0]).toContain('1× usage, 2 GB')
    expect(rows[1]).toContain('Plus')
    expect(rows[1]).toContain('Current plan')
    expect(rows[1]).not.toContain('20 GB')
    expect(rows[3]).toContain('Ultra')
    expect(rows[3]).toContain('20× usage, 250 GB')
  })

  it('shows no usage of the allowance while it is not known', async () => {
    const { screen } = await openSettings({}, ['subscription'])

    expect(screen.find('[data-testid="usage"]').exists()).toBe(false)
  })

  it.each([
    ['without a subscription', createSubscription('none')],
    ['with a yearly subscription', createSubscription('active')],
    [
      'with a subscription that renews on the same day',
      { ...createSubscription('active'), plan: 'plus-month', periodEndAt: '2027-01-12T12:00:00Z' },
    ],
  ])(
    'shows the used percent of the allowance and the day it resets %s',
    async (_state, subscription) => {
      const usage = { percent: 50, resetsAt: '2027-01-12T12:00:00Z' }
      const { screen, plugin } = await openSettings({ subscription, usage })
      expect(plugin.getRequests('GetUsage')).toHaveLength(0)

      await screen.get('[data-testid="settings-subscription"]').trigger('click')
      await flushPromises()

      expect(plugin.getRequests('GetUsage')).toHaveLength(1)

      expect(screen.get('[data-testid="usage"]').text()).toMatch(/^50%\s*used\s*Resets 12 January$/)
    },
  )

  it('shows the plan, the date it renews and the space used of the subscription the account server reads', async () => {
    const { screen } = await openSettings({}, ['subscription'])

    expect(readPlan(screen)).toBe('Plus')
    expect(screen.text()).toContain('12/03/2027')
    expect(screen.text()).toContain('12.4 GB of 20 GB')
  })

  it('says why the plans could not be read and shows the subscription it read', async () => {
    const { screen } = await openSettings(
      {
        answers: {
          ListPlans: new PluginRefusal('unavailable', 'the plans could not be read', 503),
        },
      },
      ['subscription'],
    )

    expect(screen.text()).toContain('12.4 GB of 20 GB')
    expect(getAlerts(screen)).toEqual([])
    expect(getFailures(screen)).toEqual([{ title: 'The plans could not be read', reason: '' }])
  })

  it('reports why the plans could not be read on the page of the subscription alone', async () => {
    const setup: PhoneSetup = {
      answers: { ListPlans: new PluginRefusal('unavailable', 'the plans could not be read', 503) },
    }

    const { screen } = await openSettings(setup, ['sync'])

    expect(getFailures(screen)).toEqual([])
  })

  it.each([
    ['cannot buy in Google Play', 'billingUnavailable', []],
    ['has no connection to Google Play', 'noConnection', ['alert']],
  ] as const)('shows a card about a phone that %s only for a passing reason', async (_name, failure, cards) => {
    const { screen } = await openSettings(
      { subscription: createSubscription('none'), play: { failure } },
      ['subscription'],
    )

    expect(screen.findAll('[data-testid="plan"]')).toEqual([])
    expect(screen.findAll('.notice-card').map(() => 'alert')).toEqual(cards)
  })

  it('opens the terms and the privacy policy in the browser', async () => {
    const { opened } = await openSettings({}, ['subscription'])

    await tap(/Terms of Use/)
    await tap(/Privacy Policy/)

    expect(opened).toEqual(['https://example.com/terms', 'https://example.com/privacy'])
  })
})

describe('SettingsScreen with the settings of the plugins', () => {
  it('writes chat indexing and tool availability independently', async () => {
    const { screen, apis } = await openSettings({}, ['chat-history'])
    const [toggle, tools] = screen.findAll('[role="switch"]')
    if (!toggle || !tools) throw new Error('Missing chat settings')
    expect(screen.find('.settings-group__title').exists()).toBe(false)
    expect(screen.text()).toContain('Index chats')
    expect(screen.text()).toContain('Let agents list chats')
    expect(screen.text()).not.toContain('Make chat history searchable')
    expect(toggle.attributes('aria-checked')).toBe('true')
    await toggle.trigger('click')
    await flushPromises()
    expect(toggle.attributes('aria-checked')).toBe('false')
    expect(tools.attributes('aria-checked')).toBe('true')
    await tools.trigger('click')
    await apis.state.settings.load()
    await flushPromises()
    expect(toggle.attributes('aria-checked')).toBe('false')
    expect(tools.attributes('aria-checked')).toBe('false')
  })

  it('writes the option chosen for a setting and shows it in its row', async () => {
    const { screen } = await openSettings({}, ['agent'])

    await tap(/Max Steps/)
    await tap('50')

    expect(screen.get('[data-setting="md.numen.agents.numen/maxSteps"]').text()).toContain('50')
  })

  it('reports a setting that was not saved, and shows the value in force', async () => {
    const { screen } = await openSettings({ failingActions: ['writeSettings'] }, ['agent'])

    await tap(/Max Steps/)
    await tap('50')

    expect(getFailures(screen)).toEqual([
      { title: 'Setting not saved', reason: 'Numen is not responding' },
    ])
    expect(getAlerts(screen)).toEqual([])
    expect(screen.get('[data-setting="md.numen.agents.numen/maxSteps"]').text()).toContain('25')
  })

  it('reports a choice the phone did not store', async () => {
    const { screen, apis } = await openSettings({}, ['appearance'])
    apis.state.devices.storage.setItem = () => {
      throw new Error('preferences are not available')
    }

    await tap(/Tab transition/)
    await tap('Standard')

    expect(getFailures(screen)).toEqual([
      { title: 'Tab transition not saved', reason: 'The phone could not store the setting' },
    ])
    expect(getAlerts(screen)).toEqual([])
  })

  it('shows the settings of the plex the core of the phone serves', async () => {
    const { screen } = await openSettings({}, ['plex'])

    expect(getTitle(screen)).toBe('Plex')
    expect(screen.text()).toContain('Line thickness')
  })

  it('explains the settings of the plex in their sheets, not in their rows', async () => {
    const { screen } = await openSettings({}, ['plex'])

    expect(screen.findAll('h2').map((one) => one.text())).toEqual([
      'Links',
      'Make a note active',
      'Look',
    ])
    expect(screen.text()).not.toContain('Width of the lines between notes')

    await tap(/^Line thickness/)
    expect(document.body.textContent).toContain('Width of the lines between notes')
  })
})

describe('the switch of the AI services', () => {
  const getSwitch = (screen: VueWrapper) => screen.get('[role="switch"]')

  it.each([
    ['undecided', 'false'],
    ['off', 'false'],
    ['allowed', 'true'],
  ] as const)('shows the permission %s', async (aiPermission, isChecked) => {
    const { screen } = await openSettings({ aiPermission })
    expect(getSwitch(screen).attributes('aria-checked')).toBe(isChecked)
  })

  it('gives the permission and takes it back', async () => {
    const { apis, plugin, screen } = await openSettings({ aiPermission: 'undecided' })
    await getSwitch(screen).trigger('click')
    await flushPromises()
    expect(apis.aiPermission.state.value).toBe('allowed')

    await getSwitch(screen).trigger('click')
    await flushPromises()
    expect(apis.aiPermission.state.value).toBe('off')
    expect(plugin.getRequests('SetPermission').map((one) => one.body)).toEqual([
      { state: 'allowed' },
      { state: 'off' },
    ])
  })

  it('stays off and says so when the phone could not keep the permission', async () => {
    const { screen } = await openSettings({
      aiPermission: 'undecided',
      answers: { SetPermission: new PluginRefusal('unavailable', 'the choice could not be saved', 503) },
    })
    await getSwitch(screen).trigger('click')
    await flushPromises()

    expect(getSwitch(screen).attributes('aria-checked')).toBe('false')
    expect(getFailures(screen)).toEqual([
      { title: 'AI services', reason: 'The choice could not be saved' },
    ])
  })
})
