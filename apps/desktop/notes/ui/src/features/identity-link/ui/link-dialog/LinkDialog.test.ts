/** The dialog of a device that has the account: the QR code, the new device, the code and the end. */
import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { createIdentityStore, type LinkInfo } from '@/entities/identity'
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
  around: { stallMs?: number } = {},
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
  it('has the title Link a device and lists two steps next to the QR code', async () => {
    await mountDialog(createLinkInfo())
    expect(getScreen().get('h2').text()).toBe('Link a device')
    expect(getScreen().findAll('ol li')).toHaveLength(2)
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

  it('checks the steps once linked and keeps the same two', async () => {
    await mountDialog(createLinkInfo({ phase: 'linked' }))
    expect(getScreen().findAll('ol li[data-state="done"]')).toHaveLength(2)
  })

  it('says which device is linked once linked', async () => {
    await mountDialog(createLinkInfo({ phase: 'linked', peerName: 'Phone' }))
    expect(getScreen().get('[role="status"]').text()).toBe('Phone linked')
  })

  it('shows the new device with its whole fingerprint and asks nothing more', async () => {
    await mountDialog(
      createLinkInfo({
        phase: 'confirmPeer',
        peerName: 'Phone',
        peerFingerprint: '1111 2222 3333 4444 5555 6666 7777 8888',
      }),
    )
    expect(getScreen().text()).toContain('1111 2222 3333 4444')
    expect(getScreen().text()).toContain('5555 6666 7777 8888')
    expect(getScreen().text()).not.toContain('Make sure this is your new device.')
  })

  it('ends with one action, Done, once the device is linked', async () => {
    const dialog = await mountDialog(createLinkInfo({ phase: 'linked' }))
    expect(findButton(/^Done$/)).toBeTruthy()
    expect(findButtons(/^Cancel$|^Link device$/)).toHaveLength(0)
    expect(findButtons(/^Close$/)).toStrictEqual([
      getScreen().get('[role="dialog"] header button').element,
    ])
    await click(findButton(/^Done$/))
    expect(dialog.emitted('close')).toHaveLength(1)
  })

  it('says why the core did not start the link and offers to try again', async () => {
    const startLink = () =>
      Promise.resolve({
        ok: false as const,
        error: { error: 'linkActive' as const, message: 'x' },
      })
    await mountDialog(createLinkInfo(), { startLink })
    expect(getScreen().get('[role="alert"]').text()).toContain('Another link is in progress.')
    expect(findButton(/^Try again$/)).toBeTruthy()
  })

  it('says why a link failed and offers to try again', async () => {
    await mountDialog(createLinkInfo({ phase: 'failed', reason: 'staleChain' }))
    expect(getScreen().get('[role="alert"]').text()).toContain(
      'The identity changed while linking. Try again.',
    )
    expect(findButton(/^Try again$/)).toBeTruthy()
  })

  it('keeps the device and the approval step after a failed answer', async () => {
    const link = createLinkInfo({ phase: 'confirmPeer', peerName: 'Phone' })
    const failure = new Error('Network unavailable')
    const decideLink = vi.fn()
      .mockRejectedValueOnce(failure)
      .mockResolvedValueOnce(await ok(undefined))
    await mountDialog(link, { decideLink })
    await click(findButton(/^Link device$/))
    expect(getScreen().get('[role="status"]').text()).toBe(formatError(failure))
    expect(getScreen().text()).toContain('Phone')
    await click(findButton(/^Link device$/))
    expect(decideLink).toHaveBeenCalledTimes(2)
    expect(getScreen().find('[role="status"]').exists()).toBe(false)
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

describe('the buttons of the link dialog', () => {
  const WAITING = createLinkInfo({ phase: 'waitingForChannel', qrText: '' })

  /** The buttons of the bottom row, from left to right. */
  const getActions = (): string[] =>
    getScreen()
      .findAll('[role="dialog"] button')
      .filter((one) => one.element.closest('header') === null)
      .map((one) => one.text())

  it('puts Close at the left and Copy link after it while the QR code is shown', async () => {
    await mountDialog(createLinkInfo())
    expect(getActions()).toStrictEqual(['Close', 'Copy link'])
  })

  it('does not tell the person to choose Link a device again', async () => {
    await mountDialog(createLinkInfo())
    expect(getScreen().text()).not.toContain('On this device, choose Link a device.')
  })

  it('says the server is unavailable when the link stalls, with Close at the left and Try again at the right', async () => {
    const startLink = vi.fn(() => ok(WAITING))
    await mountDialog(WAITING, { startLink }, vi.fn(), { stallMs: 1 })
    await vi.waitFor(() =>
      expect(getScreen().get('[role="alert"]').text()).toContain(
        'Numen Account server is unavailable. Try again later.',
      ),
    )
    expect(getActions()).toStrictEqual(['Close', 'Try again'])
    await click(findButton(/^Try again$/))
    await vi.waitFor(() => expect(startLink).toHaveBeenCalledTimes(2))
  })

  it("puts Don't link at the left and Link device at the right when the new device asks", async () => {
    await mountDialog(
      createLinkInfo({ phase: 'confirmPeer', peerName: 'Phone', peerFingerprint: '1111 2222' }),
    )
    expect(getActions()).toStrictEqual(["Don't link", 'Link device'])
  })
})
