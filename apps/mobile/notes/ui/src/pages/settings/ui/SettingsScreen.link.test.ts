/**
 * The link of a device on the settings screen of the phone: the phone that has the identity shows its QR code and
 * approves the computer that scanned it; the phone with none reads the code of the computer and joins its identity.
 * A test sets the link the core answers as the computer moves it on, and the camera is the outer edge.
 */
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import jsQR from 'jsqr'
import { WIRE_ERROR_CODE } from '@numen/core-client'
import { LinkScanner } from '@/features/device-link'
import { createRecoveryWordsApi } from '@/shared/api/recoveryWords'
import {
  COMPUTER_IDENTITY,
  LINK_PHASE,
  LINK_TEXT,
  NEW_DEVICE,
  createWireIdentity,
  type IdentityAnswer,
} from '@/shared/testing/identityWire'
import { createSettingsPages } from '@/testing/settings/pages'
import { createSettingsPhone, createSubscription, type PhoneSetup } from '@/testing/settings/phone'
import SettingsScreen from './SettingsScreen.vue'

const mounted: VueWrapper[] = []
const SCALE = 6

const denyCamera = (): Promise<MediaStream> =>
  Promise.reject(new DOMException('Permission denied', 'NotAllowedError'))

const CODE_SHOWN = { link: { phase: LINK_PHASE.waitingForPeer, qrText: LINK_TEXT } }
const DEVICE_ASKED = {
  link: {
    phase: LINK_PHASE.confirmPeer,
    peerName: NEW_DEVICE.name,
    peerFingerprint: NEW_DEVICE.fingerprint,
  },
}
const IDENTITY_OFFERED = {
  link: { phase: LINK_PHASE.confirmAccount, accountFingerprint: COMPUTER_IDENTITY.accountFingerprint },
}
const LINKED = { link: { phase: LINK_PHASE.linked } }

/** The answers of the core to a phone that shows its code. */
function scriptHost() {
  const startLink = vi.fn<IdentityAnswer<'startLink'>>(() => ({
    link: { phase: LINK_PHASE.waitingForChannel },
  }))
  const getLink = vi.fn<IdentityAnswer<'getLink'>>(() => CODE_SHOWN)
  const listDevices = vi.fn<IdentityAnswer<'listDevices'>>(() => ({ devices: [] }))
  const decideLink = vi.fn<IdentityAnswer<'decideLink'>>(() => {
    getLink.mockReturnValue(LINKED)
    listDevices.mockReturnValue({ devices: [{ ...NEW_DEVICE, addedAt: '2026-12-21T09:00:00Z' }] })
    return {}
  })
  const cancelLink = vi.fn<IdentityAnswer<'cancelLink'>>(() => ({}))
  return { startLink, getLink, listDevices, decideLink, cancelLink }
}

/** The answers of the core to a phone without an identity that reads the code of the computer. */
function scriptJoiner() {
  const waiting = { link: { phase: LINK_PHASE.waitingForAccept } }
  const getIdentity = vi.fn<IdentityAnswer<'getIdentity'>>(() => ({}))
  const startLink = vi.fn<IdentityAnswer<'startLink'>>(() => waiting)
  const getLink = vi.fn<IdentityAnswer<'getLink'>>(() => waiting)
  const confirmJoin = vi.fn<IdentityAnswer<'confirmJoin'>>(() => {
    getLink.mockReturnValue(LINKED)
    getIdentity.mockReturnValue({ identity: createWireIdentity(COMPUTER_IDENTITY) })
    return {}
  })
  return { getIdentity, startLink, getLink, confirmJoin }
}

async function openAccount(setup: PhoneSetup) {
  const phone = createSettingsPhone({
    words: createRecoveryWordsApi(),
    camera: denyCamera,
    ...setup,
  })
  const screen = mount(SettingsScreen, {
    props: { apis: phone.apis, stack: createSettingsPages(['account']) },
    attachTo: document.body,
  })
  mounted.push(screen)
  await flushPromises()
  return { ...phone, screen }
}

const getButton = (name: string): HTMLButtonElement => {
  const found = [...document.querySelectorAll<HTMLButtonElement>('button')].find(
    (button) => (button.getAttribute('aria-label') ?? button.textContent?.trim()) === name,
  )
  if (!found) throw new Error(`no button ${name}`)
  return found
}

async function tap(name: string): Promise<void> {
  getButton(name).click()
  await flushPromises()
}

async function tapRow(screen: VueWrapper, id: string): Promise<void> {
  await screen.get(`[data-testid="${id}"]`).trigger('click')
  await flushPromises()
}

async function readLink(): Promise<void> {
  await vi.advanceTimersByTimeAsync(500)
  await flushPromises()
}

function readCode(screen: VueWrapper): string | undefined {
  const code = screen.get('svg[role="img"]')
  const span = Number(code.attributes('viewBox')?.split(' ')[2])
  const side = span * SCALE
  const data = new Uint8ClampedArray(side * side * 4).fill(255)
  for (const [, x, y, width] of (code.get('path').attributes('d') ?? '').matchAll(/M(\d+) (\d+)h(\d+)v1h-\d+z/g)) {
    for (let row = Number(y) * SCALE; row < (Number(y) + 1) * SCALE; row++) {
      const start = (row * side + Number(x) * SCALE) * 4
      for (let at = start; at < start + Number(width) * SCALE * 4; at += 4) data.fill(0, at, at + 3)
    }
  }
  return jsQR(data, side, side)?.data
}

const getTitle = (screen: VueWrapper): string => screen.get('h1').text()

beforeEach(() => {
  vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] })
})

afterEach(() => {
  for (const screen of mounted.splice(0)) screen.unmount()
  document.body.innerHTML = ''
  vi.useRealTimers()
})

describe('SettingsScreen linking a new device', () => {
  it('shows a QR code a camera reads as the link of the phone', async () => {
    const { screen } = await openAccount({ identity: scriptHost() })

    await tapRow(screen, 'link-device')
    await readLink()

    expect(getTitle(screen)).toBe('Link a new device')
    expect(readCode(screen)).toBe(LINK_TEXT)
    expect(screen.text()).toContain('On the other device, choose Use existing and scan this code.')
  })

  it('links the computer the person approves and goes back to the identity, which lists it', async () => {
    const core = scriptHost()
    const { screen } = await openAccount({ identity: core })
    await tapRow(screen, 'link-device')
    await readLink()

    core.getLink.mockReturnValue(DEVICE_ASKED)
    await readLink()
    expect(document.body.textContent).toContain(NEW_DEVICE.fingerprint)
    await tap('Link device')
    await readLink()

    expect(core.decideLink.mock.calls.map(([sent]) => sent.approve)).toStrictEqual([true])
    expect(getTitle(screen)).toBe('Account')
    await vi.waitFor(async () => {
      await flushPromises()
      expect(screen.text()).toContain(NEW_DEVICE.name)
    })
  })

  it('cancels the link in the core when the person goes back', async () => {
    const core = scriptHost()
    const { screen } = await openAccount({ identity: core })
    await tapRow(screen, 'link-device')
    await readLink()

    await tap('Back')

    expect(core.cancelLink).toHaveBeenCalledTimes(1)
    expect(getTitle(screen)).toBe('Account')
  })
})

describe('SettingsScreen using an existing identity', () => {
  it('joins the identity of the computer whose code the camera read and shows it', async () => {
    const core = scriptJoiner()
    const { screen } = await openAccount({ identity: core })

    await tapRow(screen, 'use-existing')
    screen.getComponent(LinkScanner).vm.$emit('scanned', LINK_TEXT)
    await flushPromises()
    core.getLink.mockReturnValue(IDENTITY_OFFERED)
    await readLink()
    expect(document.body.textContent).toContain(
      `Use identity ${COMPUTER_IDENTITY.accountFingerprint} on this device?`,
    )
    await tap('Use identity')
    await readLink()

    expect(core.startLink.mock.calls.map(([sent]) => sent.scannedText)).toStrictEqual([LINK_TEXT])
    expect(core.confirmJoin.mock.calls.map(([sent]) => sent.approve)).toStrictEqual([true])
    expect(getTitle(screen)).toBe('Account')
    expect(screen.get('.code-heading__code').text().replaceAll('\n', ' ')).toBe(COMPUTER_IDENTITY.accountFingerprint)
  })

  it('reads the subscription of the identity it joined', async () => {
    let reads = 0
    const core = scriptJoiner()
    const { screen } = await openAccount({
      identity: core,
      answers: {
        GetSubscription: () => {
          reads += 1
          return createSubscription('active')
        },
      },
    })
    expect(reads).toBe(0)

    await tapRow(screen, 'use-existing')
    screen.getComponent(LinkScanner).vm.$emit('scanned', LINK_TEXT)
    await flushPromises()
    core.getLink.mockReturnValue(IDENTITY_OFFERED)
    await readLink()
    await tap('Use identity')
    await readLink()

    expect(reads).toBe(1)
  })

  it('says the camera is not allowed when the person denied it', async () => {
    const { screen } = await openAccount({ hasIdentity: false })

    await tapRow(screen, 'use-existing')
    await flushPromises()

    expect(screen.get('[role="alert"]').text()).toBe('The camera is not allowed.')
  })

  it('says why a code fails and reads again on Try again', async () => {
    const { screen } = await openAccount({
      hasIdentity: false,
      identity: { startLink: () => ({ error: WIRE_ERROR_CODE.LINK_TEXT_INVALID }) },
    })
    await tapRow(screen, 'use-existing')

    screen.getComponent(LinkScanner).vm.$emit('scanned', 'https://example.com/garden')
    await flushPromises()
    expect(screen.get('[role="alert"]').text()).toBe('This code is not a link of Numen.')
    await tap('Try again')

    expect(screen.findComponent(LinkScanner).exists()).toBe(true)
  })
})
