/**
 * How the phone links a device to the identity by a QR code: it shows its code and answers for the new device, or it
 * reads the code of the computer and joins its identity. The core is the in-memory IdentityService behind the real
 * identity client; the test plays the other device and lets each wait between two reads of the link pass.
 */
import { describe, expect, it } from 'vitest'
import { effectScope } from 'vue'
import { createIdentityApi } from '@/entities/identity'
import {
  COMPUTER_IDENTITY,
  RECOVERY_WORDS,
  createIdentityCore,
} from '@/shared/testing/identityCore'
import { LINK_TEXT, NEW_DEVICE } from '@/shared/testing/linkCore'
import { WORDS } from '../words'
import { useDeviceLink } from './useDeviceLink'

const settle = async (): Promise<void> => {
  for (let turn = 0; turn < 20; turn++) await new Promise((resolve) => setTimeout(resolve, 0))
}

/** A wait between two reads of the link that ends when the test lets it. */
function createReads() {
  const waiting: (() => void)[] = []
  let waited = 0
  const wait = (_ms: number, signal: AbortSignal): Promise<void> =>
    new Promise((resolve, reject) => {
      waited += 1
      waiting.push(resolve)
      signal.addEventListener('abort', () => reject(signal.reason), { once: true })
    })
  /** Lets the next reads of the link happen. */
  const read = async (count = 1): Promise<void> => {
    for (let done = 0; done < count; done++) {
      await settle()
      waiting.shift()?.()
      await settle()
    }
  }
  return { wait, read, getWaited: () => waited }
}

async function openHost(options: Parameters<typeof createIdentityCore>[0] = {}) {
  const core = createIdentityCore(options)
  const api = createIdentityApi(core.rpc)
  await api.createIdentity(RECOVERY_WORDS)
  const reads = createReads()
  return { core, reads, link: useDeviceLink(api.link, reads.wait) }
}

function openJoiner() {
  const core = createIdentityCore({
    link: { offeredAccount: COMPUTER_IDENTITY.accountFingerprint },
  })
  const reads = createReads()
  return { core, reads, link: useDeviceLink(createIdentityApi(core.rpc).link, reads.wait) }
}

describe('useDeviceLink on the phone that has the identity', () => {
  it('shows the QR code once the account server gave the link a channel', async () => {
    const { reads, link } = await openHost()

    await link.showCode()
    expect(link.link.value?.qrText).toBe('')
    await reads.read()

    expect(link.link.value?.qrText).toBe(LINK_TEXT)
    expect(link.problem.value).toBe('')
  })

  it('asks about the device that scanned the code and links it once the person approves', async () => {
    const { core, reads, link } = await openHost()
    await link.showCode()
    await reads.read()

    core.link.scanByNewDevice()
    await reads.read()
    expect(link.link.value).toMatchObject({
      phase: 'confirmPeer',
      peerName: NEW_DEVICE.name,
      peerFingerprint: NEW_DEVICE.fingerprint,
    })
    await link.answer(true)
    await reads.read()

    expect(core.link.sent.decided).toStrictEqual([true])
    expect(link.link.value?.phase).toBe('linked')
    expect(link.problem.value).toBe('')
  })

  it('says the new device was declined when the person declines it', async () => {
    const { core, reads, link } = await openHost()
    await link.showCode()
    core.link.scanByNewDevice()
    await reads.read()

    await link.answer(false)
    await reads.read()

    expect(core.link.sent.decided).toStrictEqual([false])
    expect(link.link.value?.phase).toBe('failed')
    expect(link.problem.value).toBe(WORDS.reason('declined'))
  })

  it('cancels the link and says the account server is unavailable when the channel does not come in 15 seconds', async () => {
    const { core, reads, link } = await openHost({ link: { readsUntilChannel: Infinity } })
    await link.showCode()

    await reads.read(30)

    expect(link.problem.value).toBe(WORDS.stalled)
    expect(link.link.value).toBeUndefined()
    expect(core.link.calls.cancelLink).toBe(1)
    expect(core.link.isRunning()).toBe(false)
  })

  it('cancels the link in the core when the screen that started it goes away', async () => {
    const core = createIdentityCore()
    const api = createIdentityApi(core.rpc)
    await api.createIdentity(RECOVERY_WORDS)
    const scope = effectScope()
    const link = scope.run(() => useDeviceLink(api.link, createReads().wait))
    await link?.showCode()

    scope.stop()
    await settle()

    expect(core.link.calls.cancelLink).toBe(1)
    expect(core.link.isRunning()).toBe(false)
  })
})

describe('useDeviceLink on a phone without an identity', () => {
  it('joins the identity of the computer whose code the camera read once the person agrees', async () => {
    const { core, reads, link } = openJoiner()

    await link.readCode(LINK_TEXT)
    core.link.offerAccount()
    await reads.read()
    expect(link.link.value).toMatchObject({
      phase: 'confirmAccount',
      accountFingerprint: COMPUTER_IDENTITY.accountFingerprint,
    })
    await link.answer(true)
    await reads.read()

    expect(core.link.sent.scanned).toStrictEqual([LINK_TEXT])
    expect(core.link.sent.joined).toStrictEqual([true])
    expect(link.link.value?.phase).toBe('linked')
    expect(core.getIdentity()?.accountFingerprint).toBe(COMPUTER_IDENTITY.accountFingerprint)
  })

  it('says a code that is not a link of Numen is refused and starts no link', async () => {
    const { core, reads, link } = openJoiner()

    await link.readCode('https://example.org/menu')

    expect(link.problem.value).toBe('This code is not a link of Numen.')
    expect(link.link.value).toBeUndefined()
    expect(core.link.isRunning()).toBe(false)
    expect(reads.getWaited()).toBe(0)
  })

  it('keeps no identity when the person does not join', async () => {
    const { core, reads, link } = openJoiner()
    await link.readCode(LINK_TEXT)
    core.link.offerAccount()
    await reads.read()

    await link.answer(false)
    await reads.read()

    expect(link.link.value?.phase).toBe('failed')
    expect(core.getIdentity()).toBeUndefined()
  })
})
