/**
 * The link calls of the IdentityService of the core, in memory: one link at a time, a QR code once the account server
 * gave the link a channel, and the other device played by the test. The phone that shows its code waits until the
 * test makes the new device scan it; the phone that reads a code waits until the test makes the other device offer its
 * identity. It counts every call it gets.
 */
import { WIRE_ERROR_CODE } from '@numen/core-client'

/** The text of the QR code the phone shows, and the one the camera of the phone reads from the computer. */
export const LINK_TEXT = 'numen://link?v=1&c=8f3a-test-channel'

/** The computer that scans the code of the phone. */
export const NEW_DEVICE = { name: 'Studio laptop', fingerprint: '5E5E 6F6F 7A7A 8B8B' } as const

const PHASE = {
  waitingForChannel: 1,
  waitingForPeer: 2,
  confirmPeer: 3,
  waitingForAccept: 4,
  confirmAccount: 6,
  linked: 7,
  failed: 8,
} as const

const ROLE = { host: 1, joiner: 2 } as const
const MODE = { show: 1, scan: 2 } as const
const REASON = { declined: 1, cancelled: 4 } as const

interface WireLink {
  phase: number
  mode: number
  role: number
  qrText: string
  peerName: string
  peerFingerprint: string
  accountFingerprint: string
  reason: number
  deviceName: string
  deviceFingerprint: string
}

/** What the link of the core reads and changes of the identity of the phone: `join` gives the phone the identity of the other device. */
export interface LinkIdentity {
  readonly getAccountFingerprint: () => string | undefined
  readonly join: (accountFingerprint: string) => void
  readonly addDevice: (device: { name: string; fingerprint: string }) => void
}

/**
 * How many reads of the link pass before the account server gives it a channel (never when Infinity), and the identity
 * the other device offers to the phone that read its code.
 */
export interface LinkCoreOptions {
  readonly readsUntilChannel?: number
  readonly offeredAccount?: string
}

const isEnded = (link: WireLink): boolean =>
  link.phase === PHASE.linked || link.phase === PHASE.failed

export function createLinkCore(identity: LinkIdentity, options: LinkCoreOptions = {}) {
  const calls = { startLink: 0, getLink: 0, decideLink: 0, confirmJoin: 0, cancelLink: 0 }
  const sent = { scanned: [] as string[], decided: [] as boolean[], joined: [] as boolean[] }
  let link: WireLink | undefined
  let readsUntilChannel = 0

  const createLink = (role: number, mode: number, phase: number): WireLink => ({
    phase,
    mode,
    role,
    qrText: '',
    peerName: '',
    peerFingerprint: '',
    accountFingerprint: identity.getAccountFingerprint() ?? '',
    reason: 0,
    deviceName: 'Pixel test',
    deviceFingerprint: '1234 5678 9ABC DEF0',
  })

  const startHost = () => {
    if (identity.getAccountFingerprint() === undefined) {
      return { error: WIRE_ERROR_CODE.NO_IDENTITY, detail: 'this device has no identity' }
    }
    readsUntilChannel = options.readsUntilChannel ?? 1
    link = createLink(ROLE.host, MODE.show, PHASE.waitingForChannel)
    return { link: { ...link } }
  }

  const startJoiner = (text: string) => {
    sent.scanned.push(text)
    if (identity.getAccountFingerprint() !== undefined) {
      return { error: WIRE_ERROR_CODE.ALREADY_EXISTS, detail: 'this device has an identity' }
    }
    if (!text.startsWith('numen://link?')) {
      return { error: WIRE_ERROR_CODE.LINK_TEXT_INVALID, detail: 'not a link' }
    }
    link = createLink(ROLE.joiner, MODE.scan, PHASE.waitingForAccept)
    return { link: { ...link } }
  }

  const end = (phase: number, reason = 0): void => {
    if (link === undefined) return
    link.phase = phase
    link.reason = reason
  }

  const handlers = {
    startLink: (request: { role: number; mode: number; scannedText: string }) => {
      calls.startLink += 1
      if (link !== undefined && !isEnded(link)) {
        return { error: WIRE_ERROR_CODE.LINK_ACTIVE, detail: 'a link is in progress' }
      }
      return request.role === ROLE.host ? startHost() : startJoiner(request.scannedText)
    },
    getLink: () => {
      calls.getLink += 1
      if (link === undefined) return { error: WIRE_ERROR_CODE.NO_LINK, detail: 'no link' }
      if (link.phase === PHASE.waitingForChannel && --readsUntilChannel <= 0) {
        link.phase = PHASE.waitingForPeer
        link.qrText = LINK_TEXT
      }
      return { link: { ...link } }
    },
    decideLink: (request: { approve: boolean }) => {
      calls.decideLink += 1
      sent.decided.push(request.approve)
      if (link?.phase !== PHASE.confirmPeer)
        return { error: WIRE_ERROR_CODE.NO_LINK, detail: 'nothing to decide' }
      end(request.approve ? PHASE.linked : PHASE.failed, request.approve ? 0 : REASON.declined)
      if (request.approve) identity.addDevice(NEW_DEVICE)
      return {}
    },
    confirmJoin: (request: { approve: boolean }) => {
      calls.confirmJoin += 1
      sent.joined.push(request.approve)
      if (link?.phase !== PHASE.confirmAccount)
        return { error: WIRE_ERROR_CODE.NO_LINK, detail: 'nothing to confirm' }
      if (request.approve) identity.join(link.accountFingerprint)
      end(request.approve ? PHASE.linked : PHASE.failed, request.approve ? 0 : REASON.declined)
      return {}
    },
    cancelLink: () => {
      calls.cancelLink += 1
      if (link !== undefined && !isEnded(link)) end(PHASE.failed, REASON.cancelled)
      return {}
    },
  }

  return {
    handlers,
    calls,
    sent,
    /** The computer scans the code the phone shows, and the phone asks the person about it. */
    scanByNewDevice: (): void => {
      if (link === undefined) return
      link.phase = PHASE.confirmPeer
      link.peerName = NEW_DEVICE.name
      link.peerFingerprint = NEW_DEVICE.fingerprint
    },
    /** The computer whose code the phone read approves the phone and offers it its identity. */
    offerAccount: (): void => {
      if (link === undefined) return
      link.phase = PHASE.confirmAccount
      link.accountFingerprint = options.offeredAccount ?? ''
    },
    /** Whether a link runs in the core. */
    isRunning: (): boolean => link !== undefined && !isEnded(link),
  }
}
