/**
 * The messages of the IdentityService of the core, as its handlers write them
 * (libs/core/kernel/adapter/window/identity), and the identity client over the answers a test gives.
 */
import { createIdentityRpc } from '@numen/core-client'
import { createCoreTransport, type CoreAnswers } from '@numen/core-client/testing'

/** How a test answers each call of the IdentityService. A call left out is unimplemented, which rejects it. */
export type IdentityAnswers = NonNullable<CoreAnswers['identity']>

/** The answer of one call, for a mock that records what was sent. */
export type IdentityAnswer<Name extends keyof IdentityAnswers> = NonNullable<IdentityAnswers[Name]>

export const createScriptedIdentityRpc = (answers: IdentityAnswers) =>
  createIdentityRpc(createCoreTransport({ identity: answers }))

/** The 12 recovery words the core makes. */
export const RECOVERY_WORDS = [
  'legal',
  'winner',
  'thank',
  'year',
  'wave',
  'sausage',
  'worth',
  'useful',
  'cactus',
  'lemon',
  'orbit',
  'yellow',
] as const

/** The recovery words of the identity of the computer. */
export const COMPUTER_WORDS = [
  'abandon',
  'ability',
  'able',
  'about',
  'above',
  'absent',
  'absorb',
  'abstract',
  'absurd',
  'abuse',
  'access',
  'accident',
] as const

/** The fingerprints of an identity made on the phone. */
export const NEW_IDENTITY = {
  accountFingerprint: '3F2A 91C0 7D4E 1B88 5A60 C2F7 0E39 84D1',
  deviceFingerprint: '1234 5678 9ABC DEF0 1234 5678 9ABC DEF0',
} as const

/** The fingerprints of the identity the words of the computer belong to. */
export const COMPUTER_IDENTITY = {
  accountFingerprint: '5B8E 20D4 0000 1111 2222 3333 4444 5555',
  deviceFingerprint: 'AAAA BBBB CCCC DDDD 0000 1111 2222 3333',
} as const

/** The other device of the identity of the phone. */
export const OTHER_DEVICE = { name: 'MacBook Air', fingerprint: '09B4 E71A 3C58 D0F2 6A1E 94B7 2D0C F863' } as const

/** The computer that scans the code of the phone. */
export const NEW_DEVICE = { name: 'Studio laptop', fingerprint: '5E5E 6F6F 7A7A 8B8B' } as const

/** The text of the QR code of a link. */
export const LINK_TEXT = 'numen://link?v=1&c=8f3a-test-channel'

/** The phases of a link, by the numbers of the protocol. */
export const LINK_PHASE = {
  waitingForChannel: 1,
  waitingForPeer: 2,
  confirmPeer: 3,
  waitingForAccept: 4,
  confirmAccount: 6,
  linked: 7,
  failed: 8,
} as const

export const LINK_ROLE = { host: 1, joiner: 2 } as const
export const LINK_MODE = { show: 1, scan: 2 } as const
export const LINK_REASON = { declined: 1, cancelled: 4 } as const

/** A removal of a device that waits for the plugins that carry it. */
export const REMOVAL_PENDING = 1

/** A removal of a device that waits for Numen Sync to be turned on. */
export const REMOVAL_HELD = 3

/** A removal of a device that ended without the account server taking it. */
export const REMOVAL_FAILED = 4

/** An identity of the phone whose backup is made, unless `overrides` say otherwise. */
export const createWireIdentity = (
  overrides: { accountFingerprint?: string; deviceFingerprint?: string; isBackedUp?: boolean } = {},
) => ({
  ...NEW_IDENTITY,
  deviceName: 'localhost',
  deviceAddedAt: '2026-12-15T10:00:00Z',
  isBackedUp: true,
  ...overrides,
})
