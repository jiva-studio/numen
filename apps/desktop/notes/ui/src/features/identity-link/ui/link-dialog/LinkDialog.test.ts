/** The dialog of a device that has the account: the QR code, the new device, the code and the end. */
import { afterEach, describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { createIdentityStore, type AccountPlugin, type LinkInfo } from '@/entities/identity'
import { formatError } from '@/shared/api/errors'
import { click, dispose, findButton, findButtons, getScreen } from '@/testing/dom'
import {
  createIdentityClient,
  createLinkInfo,
  type IdentityCalls,
  wrapIdentityClient,
} from '@/testing/identityClient'
import { HostHarness } from '../../testing/DialogHarness'

let wrapper: VueWrapper | undefined
afterEach(() => {
  if (wrapper !== undefined) dispose(wrapper)
  wrapper = undefined
})

const ok = <T>(value: T) => Promise.resolve({ ok: true as const, value })

const mountDialog = async (
  link: LinkInfo,
  overrides: Partial<IdentityCalls> = {},
  writeMessage = vi.fn(),
  around: { account?: AccountPlugin; stallMs?: number } = {},
) => {
  const client = createIdentityClient({
    startLink: () => ok(link),
    getLink: () => ok(link),
    ...overrides,
  })
  const store = createIdentityStore(wrapIdentityClient(client), writeMessage)
  wrapper = mount(HostHarness, {
    props: { calls: store.devices.link, writeMessage: store.devices.writeMessage, ...around },
    attachTo: document.body,
  })
  await flushPromises()
  return wrapper
}

describe('the dialog that links a new device', () => {
  it('has the title Link a device and lists three steps next to the QR code', async () => {
    await mountDialog(createLinkInfo())
    expect(getScreen().get('h2').text()).toBe('Link a device')
    expect(getScreen().findAll('ol li')).toHaveLength(3)
    expect(getScreen().get('svg[role="img"]').attributes('aria-label')).toBe('QR code')
    expect(getScreen().get('ol li[data-state="active"]').text()).toContain('choose Use existing')
    expect(getScreen().find('[role="status"]').exists()).toBe(false)
  })

  it('shows neither the link as a field nor the fingerprint of the identity', async () => {
    const link = createLinkInfo()
    await mountDialog(link)
    expect(getScreen().find('input').exists()).toBe(false)
    expect(getScreen().text()).not.toContain(link.accountFingerprint)
    expect(getScreen().text()).not.toContain(link.qrText)
  })

  it('copies the link with one button', async () => {
    const link = createLinkInfo()
    const writeText = vi.fn(() => Promise.resolve())
    vi.stubGlobal('navigator', { clipboard: { writeText } })
    await mountDialog(link)
    await click(findButton(/^Copy link$/))
    expect(writeText).toHaveBeenCalledWith(link.qrText)
    expect(getScreen().text()).toContain('Copied')
    vi.unstubAllGlobals()
  })

  it('reports a failed copy through the message writer', async () => {
    const link = createLinkInfo()
    const writeMessage = vi.fn()
    const failure = new Error('clipboard unavailable')
    vi.stubGlobal('navigator', {
      clipboard: { writeText: () => Promise.reject(failure) },
    })
    await mountDialog(link, {}, writeMessage)
    await click(findButton(/^Copy link$/))
    await flushPromises()
    expect(getScreen().text()).not.toContain('Copied')
    expect(writeMessage).toHaveBeenCalledWith(formatError(failure), 'error')
    vi.unstubAllGlobals()
  })

  it('keeps the place of the QR code while the channel is awaited', async () => {
    await mountDialog(createLinkInfo({ phase: 'waitingForChannel', qrText: '' }))
    expect(getScreen().find('svg[role="img"]').exists()).toBe(false)
    expect(getScreen().findAll('ol li[data-state="active"]')).toHaveLength(0)
    expect(findButton(/^Copy link$/).hasAttribute('disabled')).toBe(true)
  })

  it('shows the new device and passes the approval on', async () => {
    const link = createLinkInfo({
      phase: 'confirmPeer',
      peerName: 'Phone',
      peerFingerprint: '1111 2222',
    })
    const decideLink = vi.fn(() => ok(undefined))
    await mountDialog(link, { decideLink })
    expect(getScreen().text()).toContain('Phone')
    expect(getScreen().text()).toContain('1111 2222')
    await click(findButton(/^Link device$/))
    expect(decideLink).toHaveBeenCalledWith(true)
  })

  it('passes the decline on', async () => {
    const link = createLinkInfo({
      phase: 'confirmPeer',
      peerName: 'Phone',
      peerFingerprint: '1111 2222',
    })
    const decideLink = vi.fn(() => ok(undefined))
    await mountDialog(link, { decideLink })
    await click(findButton(/^Don't link$/))
    expect(decideLink).toHaveBeenCalledWith(false)
  })

  it('keeps the decline off while an approval is being sent', async () => {
    const link = createLinkInfo({
      phase: 'confirmPeer',
      peerName: 'Phone',
      peerFingerprint: '1111 2222',
    })
    const decideLink = vi.fn(() => new Promise<never>(() => undefined))
    await mountDialog(link, { decideLink })
    await click(findButton(/^Link device$/))
    expect(findButton(/^Don't link$/).hasAttribute('disabled')).toBe(true)
  })

  it('checks the steps once linked and keeps the same three', async () => {
    await mountDialog(createLinkInfo({ phase: 'linked' }))
    expect(getScreen().findAll('ol li[data-state="done"]')).toHaveLength(3)
  })

  it('ends with one action, Done, once the device is linked', async () => {
    await mountDialog(createLinkInfo({ phase: 'linked' }))
    expect(findButton(/^Done$/)).toBeTruthy()
    expect(findButtons(/^Cancel$|^Link device$/)).toHaveLength(0)
    expect(findButtons(/^Close$/)).toStrictEqual([
      getScreen().get('[role="dialog"] header button').element,
    ])
  })

  it('says why a link failed and offers to try again', async () => {
    await mountDialog(createLinkInfo({ phase: 'failed', reason: 'staleChain' }))
    expect(getScreen().get('[role="alert"]').text()).toContain(
      'The identity changed while linking. Try again.',
    )
    expect(findButton(/^Try again$/)).toBeTruthy()
  })

  it('cancels the link and notifies the page when it closes', async () => {
    const cancelLink = vi.fn(() => ok(undefined))
    const dialog = await mountDialog(createLinkInfo(), { cancelLink })
    await getScreen().get('[role="dialog"]').trigger('keydown', { key: 'Escape' })
    expect(dialog.emitted('close')).toHaveLength(1)
    dialog.unmount()
    await flushPromises()
    expect(cancelLink).toHaveBeenCalledOnce()
  })
})

describe('the link of a new device and Numen Account', () => {
  const WAITING = createLinkInfo({ phase: 'waitingForChannel', qrText: '' })
  const NOTE =
    'Devices exchange encrypted messages through the Numen Account server. It cannot read them.'

  /** Numen Account as the window sees it; turning it on lets the link the core holds go on to its QR code. */
  const createAccount = (isEnabled: boolean, onEnabled: () => void = () => undefined) => {
    const isOn = ref(isEnabled)
    const account: AccountPlugin = {
      isEnabled: isOn,
      enable: vi.fn(() => {
        isOn.value = true
        onEnabled()
        return Promise.resolve()
      }),
    }
    return account
  }

  it('offers Connect via Numen Account with what the server sees while Numen Account is off', async () => {
    await mountDialog(WAITING, {}, vi.fn(), { account: createAccount(false) })
    expect(findButton(/^Connect via Numen Account$/)).toBeTruthy()
    expect(getScreen().get('[role="dialog"]').text()).toContain(NOTE)
    expect(getScreen().text()).not.toContain('Linking needs Numen Account')
    expect(findButtons(/^Enable Numen Account$/)).toHaveLength(0)
  })

  it('turns Numen Account on and shows the QR code in the same dialog', async () => {
    let link = WAITING
    const account = createAccount(false, () => {
      link = createLinkInfo()
    })
    await mountDialog(WAITING, { getLink: () => ok(link) }, vi.fn(), { account })
    await click(findButton(/^Connect via Numen Account$/))
    expect(account.enable).toHaveBeenCalledOnce()
    await vi.waitFor(() => expect(getScreen().find('svg[role="img"]').exists()).toBe(true))
    expect(getScreen().get('[role="dialog"] h2').text()).toBe('Link a device')
    expect(findButtons(/^Connect via Numen Account$/)).toHaveLength(0)
  })

  it('starts a link that stalled while Numen Account was off again once it is turned on', async () => {
    const startLink = vi.fn(() => ok(WAITING))
    const cancelLink = vi.fn(() => ok(undefined))
    const account = createAccount(false)
    await mountDialog(WAITING, { startLink, cancelLink }, vi.fn(), { account, stallMs: 1 })
    await vi.waitFor(() => expect(cancelLink).toHaveBeenCalledOnce())
    expect(findButton(/^Try again$/)).toBeTruthy()
    expect(getScreen().text()).not.toContain('Numen Account server is unavailable')
    await click(findButton(/^Connect via Numen Account$/))
    await vi.waitFor(() => expect(startLink).toHaveBeenCalledTimes(2))
  })

  it('says the server is unavailable when Numen Account is on and the link stalls, and tries again', async () => {
    const startLink = vi.fn(() => ok(WAITING))
    await mountDialog(WAITING, { startLink }, vi.fn(), { account: createAccount(true), stallMs: 1 })
    await vi.waitFor(() =>
      expect(getScreen().get('[role="alert"]').text()).toContain(
        'Numen Account server is unavailable. Try again later.',
      ),
    )
    expect(findButtons(/^Connect via Numen Account$/)).toHaveLength(0)
    await click(findButton(/^Try again$/))
    await vi.waitFor(() => expect(startLink).toHaveBeenCalledTimes(2))
  })

  it('shows the QR code and no Numen Account button while Numen Account is on', async () => {
    await mountDialog(createLinkInfo(), {}, vi.fn(), { account: createAccount(true) })
    expect(getScreen().find('svg[role="img"]').exists()).toBe(true)
    expect(findButtons(/^Connect via Numen Account$/)).toHaveLength(0)
    expect(getScreen().text()).not.toContain(NOTE)
  })
})
