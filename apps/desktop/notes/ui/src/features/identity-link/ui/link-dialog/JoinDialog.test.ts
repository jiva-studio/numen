/** The dialog of a new device: the camera, the pasted link on request, and the account. */
import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { createIdentityStore, type LinkInfo } from '@/entities/identity'
import { formatError } from '@/shared/api/errors'
import { createFakeCamera } from '@/testing/fakeCamera'
import {
  click,
  dispose,
  enterText,
  findButton,
  findButtons,
  getScreen,
  textInputs,
} from '@/testing/dom'
import {
  createIdentityClient,
  createLinkInfo,
  type IdentityCalls,
  wrapIdentityClient,
} from '@/testing/identityClient'
import { JoinHarness } from '../../testing/DialogHarness'

let wrapper: VueWrapper | undefined
afterEach(() => {
  vi.useRealTimers()
  vi.restoreAllMocks()
  if (wrapper !== undefined) dispose(wrapper)
  wrapper = undefined
})

const ok = <T>(value: T) => Promise.resolve({ ok: true as const, value })

const NO_CAMERA = () => Promise.reject(new DOMException('none', 'NotFoundError'))
const STARTING_CAMERA = () => new Promise<MediaStream>(() => undefined)

const mountDialog = async (
  link: LinkInfo,
  overrides: Partial<IdentityCalls> = {},
  camera: () => Promise<MediaStream> = NO_CAMERA,
) => {
  const client = createIdentityClient({
    startLink: () => ok(link),
    getLink: () => ok(link),
    ...overrides,
  })
  const store = createIdentityStore(wrapIdentityClient(client), vi.fn())
  wrapper = mount(JoinHarness, {
    props: { calls: store.devices.link, camera },
    attachTo: document.body,
  })
  await flushPromises()
  return wrapper
}

const mountWithLink = async (link: LinkInfo, overrides: Partial<IdentityCalls> = {}) => {
  const dialog = await mountDialog(link, overrides)
  await click(findButton(/^Paste link$/))
  await enterText(textInputs()[0] as HTMLInputElement, 'numen://link?v=1')
  await click(findButton(/^Use link$/))
  return dialog
}

describe('the dialog that joins an identity', () => {
  it('has a short title and says in the frame of the camera that the machine has none instead of showing the field', async () => {
    vi.useFakeTimers()
    await mountDialog(createLinkInfo({ role: 'joiner' }))
    await vi.advanceTimersByTimeAsync(3100)
    expect(getScreen().get('h2').text()).toBe('Use existing')
    expect(getScreen().get('[role="alert"]').text()).toBe('No camera found.')
    expect(getScreen().text()).toContain('Scan the code shown on your other device.')
    expect(getScreen().find('input').exists()).toBe(false)
    expect(findButtons(/^Use link$/)).toHaveLength(0)
  })

  it('has only the close button of the head while it scans, and no Cancel', async () => {
    await mountDialog(createLinkInfo({ role: 'joiner' }), {}, STARTING_CAMERA)
    expect(findButtons(/^Paste link$/)).toHaveLength(1)
    expect(findButtons(/^Close$/)).toHaveLength(1)
    expect(findButtons(/^Cancel$/)).toHaveLength(0)
    await click(findButton(/^Paste link$/))
    expect(findButtons(/^Use link$/)).toHaveLength(1)
    expect(findButtons(/^Close$/)).toHaveLength(1)
    expect(findButtons(/^Cancel$/)).toHaveLength(0)
  })

  it('shows the field only after the person chooses to paste where the machine has no camera', async () => {
    vi.useFakeTimers()
    await mountDialog(createLinkInfo({ role: 'joiner' }))
    await vi.advanceTimersByTimeAsync(3100)
    await click(findButton(/^Paste link$/))
    expect(getScreen().text()).toContain('Paste the link shown on your other device.')
    expect(getScreen().text()).not.toContain('No camera found.')
    expect(getScreen().find('label').exists()).toBe(false)
    expect(getScreen().get('input').attributes('aria-label')).toBe('Link from the other device')
  })

  it('offers the field only after the person chooses to paste where the machine has a camera', async () => {
    const startLink = vi.fn(() => ok(createLinkInfo({ phase: 'waitingForAccept', mode: 'scan' })))
    await mountDialog(createLinkInfo({ role: 'joiner' }), { startLink }, STARTING_CAMERA)
    expect(getScreen().find('input').exists()).toBe(false)
    expect(findButtons(/^Use link$/)).toHaveLength(0)

    await click(findButton(/^Paste link$/))
    expect(getScreen().find('video').exists()).toBe(false)
    expect(getScreen().text()).toContain('Paste the link shown on your other device.')
    await enterText(textInputs()[0] as HTMLInputElement, 'numen://link?v=1')
    await click(findButton(/^Use link$/))
    expect(startLink).toHaveBeenCalledWith('joiner', 'scan', 'numen://link?v=1')
  })

  it('shows the camera and says where to point it', async () => {
    await mountDialog(createLinkInfo({ role: 'joiner' }), {}, STARTING_CAMERA)
    expect(getScreen().find('video').exists()).toBe(true)
    expect(getScreen().text()).toContain('Scan the code shown on your other device.')
  })

  it('shows a spinner in the frame of the camera while it starts and no field', async () => {
    vi.useFakeTimers()
    await mountDialog(createLinkInfo({ role: 'joiner' }), {}, STARTING_CAMERA)
    await vi.advanceTimersByTimeAsync(5000)
    expect(getScreen().get('[role="status"]').attributes('aria-label')).toBe('Starting the camera')
    expect(textInputs()).toHaveLength(0)
    expect(findButtons(/^Paste link$/)).toHaveLength(1)
  })

  it('opens the camera that shows up on a later try', async () => {
    vi.useFakeTimers()
    const eye = createFakeCamera()
    eye.camera
      .mockRejectedValueOnce(new DOMException('none', 'NotFoundError'))
      .mockRejectedValueOnce(new DOMException('none', 'NotFoundError'))
    await mountDialog(createLinkInfo({ role: 'joiner' }), {}, eye.camera)
    await vi.advanceTimersByTimeAsync(3100)
    expect(getScreen().find('[role="alert"]').exists()).toBe(false)
    expect(getScreen().find('video').exists()).toBe(true)
    expect(eye.camera).toHaveBeenCalledTimes(3)
  })

  it('scans again from a button after a code that is not a link', async () => {
    vi.useFakeTimers()
    const eye = createFakeCamera()
    const startLink = vi
      .fn()
      .mockResolvedValueOnce({ ok: false, error: { error: 'linkTextInvalid', message: 'x' } })
      .mockResolvedValue(await ok(createLinkInfo({ phase: 'waitingForAccept', mode: 'scan' })))
    const client = createIdentityClient({ startLink })
    const store = createIdentityStore(wrapIdentityClient(client), vi.fn())
    wrapper = mount(JoinHarness, {
      props: { calls: store.devices.link, camera: eye.camera },
      attachTo: document.body,
    })
    await flushPromises()
    eye.show('https://example.com')
    await eye.waitFrames(1)
    expect(getScreen().get('[role="alert"]').text()).toBe('This text is not the link of a QR code.')
    expect(eye.camera).toHaveBeenCalledOnce()

    await click(findButton(/^Try again$/))
    await flushPromises()
    expect(eye.camera).toHaveBeenCalledTimes(2)
    expect(findButtons(/^Try again$/)).toHaveLength(0)
    expect(getScreen().find('[role="alert"]').exists()).toBe(false)

    eye.show('numen://link?v=1')
    await eye.waitFrames(1)
    expect(startLink).toHaveBeenLastCalledWith('joiner', 'scan', 'numen://link?v=1')
  })

  it('says that the camera is not allowed and keeps the scan without the field', async () => {
    await mountDialog(createLinkInfo({ role: 'joiner' }), {}, () =>
      Promise.reject(new DOMException('no', 'NotAllowedError')),
    )
    expect(getScreen().get('[role="alert"]').text()).toBe('The camera is not allowed.')
    expect(getScreen().text()).toContain('Scan the code shown on your other device.')
    expect(textInputs()).toHaveLength(0)
    expect(findButtons(/^Paste link$/)).toHaveLength(1)
  })
  it('starts as the scanner with the link pasted', async () => {
    const startLink = vi.fn(() => ok(createLinkInfo({ phase: 'waitingForAccept', mode: 'scan' })))
    await mountWithLink(createLinkInfo(), { startLink })
    expect(startLink).toHaveBeenCalledWith('joiner', 'scan', 'numen://link?v=1')
  })

  it('shows the name and the fingerprint of a new device that waits to join', async () => {
    const link = createLinkInfo({
      role: 'joiner',
      phase: 'waitingForAccept',
      mode: 'scan',
      accountFingerprint: '',
    })
    await mountWithLink(link)
    expect(getScreen().text()).toContain(link.deviceName)
    expect(getScreen().text()).toContain(link.deviceFingerprint)
  })

  it('shows a refused link and stays on the form', async () => {
    const startLink = () =>
      Promise.resolve({
        ok: false as const,
        error: { error: 'linkTextInvalid' as const, message: 'x' },
      })
    await mountDialog(createLinkInfo(), { startLink })
    await click(findButton(/^Paste link$/))
    await enterText(textInputs()[0] as HTMLInputElement, 'nonsense')
    await click(findButton(/^Use link$/))
    const input = textInputs()[0]!
    const message = getScreen().get('[role="alert"]')
    expect(message.text()).toBe('This text is not the link of a QR code.')
    expect(input.value).toBe('nonsense')
    expect(input.getAttribute('aria-invalid')).toBe('true')
    expect(input.getAttribute('aria-describedby')).toBe(message.attributes('id'))
    await enterText(input, 'numen://link?v=1')
    expect(input.hasAttribute('aria-invalid')).toBe(false)
    expect(getScreen().find('[role="alert"]').exists()).toBe(false)
  })

  it('keeps the pasted link and retries it after a network failure', async () => {
    const link = createLinkInfo({ role: 'joiner', phase: 'waitingForAccept', mode: 'scan' })
    const failure = new Error('Network unavailable')
    const startLink = vi.fn()
      .mockRejectedValueOnce(failure)
      .mockResolvedValueOnce(await ok(link))
    await mountWithLink(link, { startLink })
    const input = textInputs()[0]!
    expect(input.value).toBe('numen://link?v=1')
    expect(input.hasAttribute('aria-invalid')).toBe(false)
    expect(getScreen().get('[role="status"]').text()).toBe(formatError(failure))
    await click(findButton(/^Use link$/))
    expect(startLink).toHaveBeenCalledTimes(2)
    expect(startLink).toHaveBeenLastCalledWith('joiner', 'scan', 'numen://link?v=1')
    expect(getScreen().text()).toContain(link.deviceName)
  })

  it('does not mark an edited link invalid when an earlier request fails', async () => {
    let fail: () => void = () => undefined
    const startLink = () =>
      new Promise<Awaited<ReturnType<IdentityCalls['startLink']>>>((resolve) => {
        fail = () => resolve({ ok: false, error: { error: 'linkTextInvalid', message: 'x' } })
      })
    await mountWithLink(createLinkInfo(), { startLink })
    const input = textInputs()[0]!
    await enterText(input, 'numen://link?v=2')
    fail()
    await flushPromises()
    expect(input.value).toBe('numen://link?v=2')
    expect(input.hasAttribute('aria-invalid')).toBe(false)
    expect(getScreen().find('[role="alert"]').exists()).toBe(false)
  })

  it('asks the new device to join the identity and passes the answer on', async () => {
    const link = createLinkInfo({
      phase: 'confirmAccount',
      role: 'joiner',
      accountFingerprint: '3F2A 91C0',
    })
    const confirmJoin = vi.fn(() => ok(undefined))
    await mountWithLink(link, { confirmJoin })
    expect(getScreen().text()).toContain('Use identity 3F2A 91C0 on this device?')
    await click(findButton(/^Use identity$/))
    expect(confirmJoin).toHaveBeenCalledWith(true)
  })

  it('emits linked once the link is finished', async () => {
    const dialog = await mountWithLink(createLinkInfo({ phase: 'linked', role: 'joiner' }))
    expect(getScreen().text()).toContain('The device is linked')
    expect(dialog.emitted('linked')).toHaveLength(1)
  })
})
