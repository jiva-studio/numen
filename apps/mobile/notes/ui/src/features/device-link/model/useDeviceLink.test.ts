/**
 * How the phone links a device to the identity by a QR code: it shows its code and answers for the new device, or it
 * reads the code of the computer and joins its identity. The test sets the link the core answers and lets each wait
 * between two reads of it pass.
 */
import { describe, expect, it, vi } from 'vitest'
import { effectScope } from 'vue'
import { WIRE_ERROR_CODE } from '@numen/core-client'
import { createIdentityApi } from '@/entities/identity'
import {
  COMPUTER_IDENTITY,
  LINK_PHASE,
  LINK_REASON,
  LINK_TEXT,
  NEW_DEVICE,
  createScriptedIdentityRpc,
  type IdentityAnswer,
} from '@/shared/testing/identityWire'
import { useDeviceLink } from './useDeviceLink'

const settle = async (): Promise<void> => {
  for (let turn = 0; turn < 20; turn++) await new Promise((resolve) => setTimeout(resolve, 0))
}

function createReads() {
  const waiting: (() => void)[] = []
  let waited = 0
  const wait = (_ms: number, signal: AbortSignal): Promise<void> =>
    new Promise((resolve, reject) => {
      waited += 1
      waiting.push(resolve)
      signal.addEventListener('abort', () => reject(signal.reason), { once: true })
    })
  const read = async (count = 1): Promise<void> => {
    for (let done = 0; done < count; done++) {
      await settle()
      waiting.shift()?.()
      await settle()
    }
  }
  return { wait, read, getWaited: () => waited }
}

const WAITING_FOR_CHANNEL = { link: { phase: LINK_PHASE.waitingForChannel } }
const CODE_SHOWN = { link: { phase: LINK_PHASE.waitingForPeer, qrText: LINK_TEXT } }
const DEVICE_ASKED = {
  link: {
    phase: LINK_PHASE.confirmPeer,
    peerName: NEW_DEVICE.name,
    peerFingerprint: NEW_DEVICE.fingerprint,
  },
}
const IDENTITY_OFFERED = {
  link: {
    phase: LINK_PHASE.confirmAccount,
    accountFingerprint: COMPUTER_IDENTITY.accountFingerprint,
  },
}
const LINKED = { link: { phase: LINK_PHASE.linked } }
const DECLINED = { link: { phase: LINK_PHASE.failed, reason: LINK_REASON.declined } }

function openLink(started: { link: { phase: number } }) {
  const startLink = vi.fn<IdentityAnswer<'startLink'>>(() => started)
  const getLink = vi.fn<IdentityAnswer<'getLink'>>(() => started)
  const decideLink = vi.fn<IdentityAnswer<'decideLink'>>(() => ({}))
  const confirmJoin = vi.fn<IdentityAnswer<'confirmJoin'>>(() => ({}))
  const cancelLink = vi.fn<IdentityAnswer<'cancelLink'>>(() => ({}))
  const reads = createReads()
  const api = createIdentityApi(
    createScriptedIdentityRpc({ startLink, getLink, decideLink, confirmJoin, cancelLink }),
  ).link
  return { startLink, getLink, decideLink, confirmJoin, cancelLink, reads, api }
}

function openHost() {
  const phone = openLink(WAITING_FOR_CHANNEL)
  return { ...phone, link: useDeviceLink(phone.api, phone.reads.wait) }
}

function openJoiner() {
  const phone = openLink({ link: { phase: LINK_PHASE.waitingForAccept } })
  return { ...phone, link: useDeviceLink(phone.api, phone.reads.wait) }
}

describe('useDeviceLink on the phone that has the identity', () => {
  it('shows the QR code once the account server gave the link a channel', async () => {
    const { getLink, reads, link } = openHost()

    await link.showCode()
    expect(link.link.value?.qrText).toBe('')
    getLink.mockReturnValue(CODE_SHOWN)
    await reads.read()

    expect(link.link.value?.qrText).toBe(LINK_TEXT)
    expect(link.problem.value).toBe('')
  })

  it('asks about the device that scanned the code and links it once the person approves', async () => {
    const { getLink, decideLink, confirmJoin, reads, link } = openHost()
    await link.showCode()

    getLink.mockReturnValue(DEVICE_ASKED)
    await reads.read()
    expect(link.link.value).toMatchObject({
      phase: 'confirmPeer',
      peerName: NEW_DEVICE.name,
      peerFingerprint: NEW_DEVICE.fingerprint,
    })
    await link.answer(true)
    getLink.mockReturnValue(LINKED)
    await reads.read()

    expect(decideLink.mock.calls.map(([sent]) => sent.approve)).toStrictEqual([true])
    expect(confirmJoin).not.toHaveBeenCalled()
    expect(link.link.value?.phase).toBe('linked')
    expect(link.problem.value).toBe('')
  })

  it('says the new device was declined when the person declines it', async () => {
    const { getLink, decideLink, reads, link } = openHost()
    await link.showCode()
    getLink.mockReturnValue(DEVICE_ASKED)
    await reads.read()

    await link.answer(false)
    getLink.mockReturnValue(DECLINED)
    await reads.read()

    expect(decideLink.mock.calls.map(([sent]) => sent.approve)).toStrictEqual([false])
    expect(link.link.value?.phase).toBe('failed')
    expect(link.problem.value).toBe('The new device was declined.')
  })

  it('says the account server is unavailable when the channel stalls', async () => {
    const { reads, link } = openHost()
    await link.showCode()

    await reads.read(30)

    expect(link.problem.value).toBe('The account server is unavailable. Try again later.')
    expect(link.link.value).toBeUndefined()
  })

  it('shows the last read error and clears the link when the reader stops', async () => {
    const { getLink, reads, link } = openHost()
    await link.showCode()
    getLink.mockReturnValue({ error: WIRE_ERROR_CODE.LINK_TEXT_INVALID })
    await reads.read(6)
    expect(link.problem.value).toBe('This code is not a link of Numen.')
    expect(link.link.value).toBeUndefined()
  })

  it('cancels the link in the core when the screen that started it goes away', async () => {
    const { cancelLink, reads, api } = openLink(WAITING_FOR_CHANNEL)
    const scope = effectScope()
    const link = scope.run(() => useDeviceLink(api, reads.wait))
    await link?.showCode()

    scope.stop()
    await settle()

    expect(cancelLink).toHaveBeenCalledTimes(1)
  })
})

describe('useDeviceLink on a phone without an identity', () => {
  it('joins the identity of the computer whose code the camera read once the person agrees', async () => {
    const { startLink, getLink, decideLink, confirmJoin, reads, link } = openJoiner()

    await link.readCode(LINK_TEXT)
    getLink.mockReturnValue(IDENTITY_OFFERED)
    await reads.read()
    expect(link.link.value).toMatchObject({
      phase: 'confirmAccount',
      accountFingerprint: COMPUTER_IDENTITY.accountFingerprint,
    })
    await link.answer(true)
    getLink.mockReturnValue(LINKED)
    await reads.read()

    expect(startLink.mock.calls.map(([sent]) => sent.scannedText)).toStrictEqual([LINK_TEXT])
    expect(confirmJoin.mock.calls.map(([sent]) => sent.approve)).toStrictEqual([true])
    expect(decideLink).not.toHaveBeenCalled()
    expect(link.link.value?.phase).toBe('linked')
  })

  it('says a code is not a link of Numen and reads no link', async () => {
    const { startLink, getLink, reads, link } = openJoiner()
    startLink.mockReturnValue({ error: WIRE_ERROR_CODE.LINK_TEXT_INVALID })

    await link.readCode('https://example.org/menu')
    await settle()

    expect(link.problem.value).toBe('This code is not a link of Numen.')
    expect(link.link.value).toBeUndefined()
    expect(getLink).not.toHaveBeenCalled()
    expect(reads.getWaited()).toBe(0)
  })

  it('declines the identity when the person does not join', async () => {
    const { getLink, confirmJoin, reads, link } = openJoiner()
    await link.readCode(LINK_TEXT)
    getLink.mockReturnValue(IDENTITY_OFFERED)
    await reads.read()

    await link.answer(false)
    getLink.mockReturnValue(DECLINED)
    await reads.read()

    expect(confirmJoin.mock.calls.map(([sent]) => sent.approve)).toStrictEqual([false])
    expect(link.link.value?.phase).toBe('failed')
  })
})
