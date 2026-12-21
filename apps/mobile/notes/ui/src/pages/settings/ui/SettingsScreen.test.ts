/**
 * The settings screen of the phone over a phone held in memory: the identity made, checked and restored there, the
 * vault of the phone synced with a vault in the cloud, the subscription bought or switched, and a setting a plugin
 * declares written. The native half is the NumenCore plugin of Capacitor.
 */
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import type * as Capacitor from '@capacitor/core'
import { createRecoveryWordsApi } from '@/shared/api/recoveryWords'
import { COMPUTER_WORDS, RECOVERY_WORDS } from '@/shared/testing/identityCore'
import { PluginRefusal } from '@/shared/testing/pluginFetch'
import { createSettingsPhone, createSubscription, type PhoneSetup } from '@/testing/settings/phone'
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
  const phone = await createSettingsPhone({ words: createRecoveryWordsApi(), ...setup })
  const screen = mount(SettingsScreen, {
    props: { apis: phone.apis, vaultName: 'Garden', start },
    attachTo: document.body,
  })
  mounted.push(screen)
  await flushPromises()
  return { ...phone, screen }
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

async function writeCheckedWords(screen: VueWrapper, words: readonly string[]): Promise<void> {
  for (const field of screen.findAll('input')) {
    const position = Number((field.attributes('aria-label') ?? '').replace('Word ', ''))
    await field.setValue(words[position - 1] ?? '')
  }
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
  it('closes on Back on its first page and goes back one page elsewhere', async () => {
    const { screen } = await openSettings({}, ['sync'])
    expect(getTitle(screen)).toBe('Sync')

    await tap('Back')
    expect(getTitle(screen)).toBe('Settings')
    expect(screen.emitted('close')).toBeUndefined()
    await tap('Back')
    expect(screen.emitted('close')).toHaveLength(1)
  })

  it('names the identity and the plan of the subscription on its first page', async () => {
    const { screen } = await openSettings()

    expect(screen.get('[data-testid="settings-account"]').text()).toContain('Identity 7C1D … BBBB')
    expect(screen.get('[data-testid="settings-subscription"]').text()).toContain('100 GB yearly')
  })
})

describe('SettingsScreen making an identity', () => {
  it('offers to create an identity or to restore one from words', async () => {
    const { screen } = await openSettings({ hasIdentity: false }, ['account'])

    expect(screen.find('[data-testid="create-identity"]').exists()).toBe(true)
    expect(screen.find('[data-testid="restore-from-words"]').exists()).toBe(true)
  })

  it('shows the new words, creates the identity once they are written down, and asks for three of them', async () => {
    const { screen, core } = await openSettings({ hasIdentity: false }, ['account'])
    await tap(/Create identity/)
    expect(screen.get('[data-testid="recovery-words"]').text()).toContain(RECOVERY_WORDS[0])
    expect(core.sent.created).toEqual([])

    await tap('Written down')

    expect(core.sent.created).toEqual([[...RECOVERY_WORDS]])
    expect(getTitle(screen)).toBe('Check the words')
    expect(screen.findAll('input')).toHaveLength(3)
  })

  it('shares and copies the new words from the foot of the page', async () => {
    await openSettings({ hasIdentity: false }, ['account'])
    await tap(/Create identity/)

    await tap('Save')
    await tap('Copy')

    expect(numenCore.shareText).toHaveBeenCalledWith({ text: expect.stringContaining('1. legal') })
    expect(numenCore.copySensitiveText).toHaveBeenCalledWith({ text: expect.stringContaining('12. yellow') })
  })

  it('makes the backup with the three right words and goes back to the identity', async () => {
    const { screen } = await openSettings({ hasIdentity: false }, ['account'])
    await tap(/Create identity/)
    await tap('Written down')

    await writeCheckedWords(screen, RECOVERY_WORDS)
    await tap('Continue')

    expect(getTitle(screen)).toBe('Account')
    expect(screen.text()).toContain('Recovery words checked')
  })

  it('stays on the check and says so when a word is wrong', async () => {
    const { screen, core } = await openSettings({ hasIdentity: false }, ['account'])
    await tap(/Create identity/)
    await tap('Written down')

    await writeCheckedWords(screen, RECOVERY_WORDS.map(() => 'river'))
    await tap('Continue')

    expect(getTitle(screen)).toBe('Check the words')
    expect(screen.get('[role="alert"]').text()).toBe('Some words are not valid.')
    expect(core.sent.confirmed).toEqual([])
  })

  it('restores the identity of the computer from its 12 words', async () => {
    const { screen, core } = await openSettings({ hasIdentity: false }, ['account'])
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

    expect(core.sent.restored.map((one) => one.words)).toEqual([[...COMPUTER_WORDS]])
    expect(screen.text()).toContain('3F2A 91C0')
  })

  it('replaces an identity without backup by the one of the computer once the person agrees', async () => {
    const { screen, core } = await openSettings({ isBackedUp: false }, ['account'])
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

    expect(core.sent.restored.map((one) => one.replaceUnsavedIdentity)).toEqual([true])
    expect(screen.text()).toContain('3F2A 91C0')
  })

  it('keeps the identity without backup when the person cancels the replace', async () => {
    const { screen, core } = await openSettings({ isBackedUp: false }, ['account'])
    await tap(/Restore from words/)

    await tap('Cancel')

    expect(getTitle(screen)).toBe('Account')
    expect(core.sent.restored).toEqual([])
    expect(screen.find('textarea').exists()).toBe(false)
  })

  it('counts the words typed for a restore', async () => {
    const { screen } = await openSettings({ hasIdentity: false }, ['account'])
    await tap(/Restore from words/)

    await screen.get('textarea').setValue(COMPUTER_WORDS.slice(0, 11).join(' '))

    expect(screen.text()).toContain('11 of 12 words')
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

  it('shows no word and says why when the screen lock does not pass', async () => {
    numenCore.checkScreenLock.mockRejectedValue(new Error('the screen lock was cancelled'))
    const { screen } = await openSettings({ isBackedUp: false })

    await tap(/Back up your identity/)

    expect(getTitle(screen)).toBe('Account')
    expect(screen.find('[data-testid="recovery-words"]').exists()).toBe(false)
  })
})

describe('SettingsScreen syncing the vault of the phone', () => {
  it('connects the vault of the phone to a vault in the cloud after the sheet confirms it', async () => {
    const { screen, plugin } = await openSettings({ isConnected: false }, ['sync'])
    await vi.waitFor(async () => {
      await flushPromises()
      expect(screen.find('[data-vault-name="Reading"]').exists()).toBe(true)
    })

    await screen.get('[data-vault-name="Reading"]').trigger('click')
    await flushPromises()
    await tap('Turn on sync')

    expect(plugin.requests.filter((one) => one.method === 'ConnectVault').map((one) => one.body)).toEqual([
      { vaultId: 'vault-phone', mode: 'existing', remoteId: 'remote-Reading' },
    ])
  })

  it('asks again when notes of the phone have another text in the cloud', async () => {
    const { screen, plugin } = await openSettings(
      { isConnected: false, answers: { PreviewConnect: { differCount: 2 } } },
      ['sync'],
    )
    await vi.waitFor(async () => {
      await flushPromises()
      expect(screen.find('[data-vault-name="Reading"]').exists()).toBe(true)
    })
    await screen.get('[data-vault-name="Reading"]').trigger('click')
    await flushPromises()
    await tap('Turn on sync')
    expect(plugin.requests.some((one) => one.method === 'ConnectVault')).toBe(false)

    await tap('Get anyway')

    expect(plugin.requests.filter((one) => one.method === 'ConnectVault')).toHaveLength(1)
  })
})

describe('SettingsScreen with the subscription', () => {
  it('shows the prices of the period chosen', async () => {
    const { screen } = await openSettings({ subscription: createSubscription('none') }, ['subscription'])
    expect(screen.text()).toContain('$5 / month')

    screen.get('[role="radio"][value="yearly"]').element.dispatchEvent(new MouseEvent('click', { bubbles: true }))
    await flushPromises()

    expect(screen.text()).toContain('$48 / year')
    expect(screen.text()).not.toContain('$5 / month')
    expect(screen.text()).toContain('Save 20%')
  })

  it('opens the payment page of the plan the person subscribes to', async () => {
    const { opened } = await openSettings({ subscription: createSubscription('none') }, ['subscription'])

    await tap(/^100 GB/)
    await tap('Subscribe')

    expect(opened).toEqual(['https://example.com/checkout'])
  })

  it('switches an active subscription to another plan after asking', async () => {
    const { screen, plugin } = await openSettings({}, ['subscription', 'plans'])

    await tap(/^250 GB/)
    await tap('Switch to 250 GB yearly')

    expect(plugin.requests.filter((one) => one.method === 'ChangePlan').map((one) => one.body)).toEqual([
      { plan: 'pro-year', requestId: expect.any(String) },
    ])
    expect(screen.text()).toContain('Current plan')
  })

  it('says on the plans why a switch failed', async () => {
    const { screen } = await openSettings(
      { answers: { ChangePlan: new PluginRefusal('unavailable', 'the account server did not answer', 503) } },
      ['subscription', 'plans'],
    )

    await tap(/^250 GB/)
    await tap('Switch to 250 GB yearly')

    expect(getTitle(screen)).toBe('Change plan')
    expect(screen.get('[role="alert"]').text()).toContain('the account server did not answer')
  })

  it('opens the page of the payment provider to manage the subscription', async () => {
    const { opened } = await openSettings({}, ['subscription'])

    await tap(/Manage subscription/)

    expect(opened).toEqual(['https://example.com/portal'])
  })
})

describe('SettingsScreen with the settings of the plugins', () => {
  it('writes the option chosen for a setting and shows it in its row', async () => {
    const { screen } = await openSettings({}, ['sync'])

    await tap(/Sync interval/)
    await tap('5 minutes')

    expect(screen.text()).toContain('5 minutes')
  })
})
