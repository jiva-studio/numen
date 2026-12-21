/**
 * The IdentityService of the core, in memory, behind the real identity client: the words it makes, the identity it
 * keeps with its words until the check of three of them makes the backup, and a restore that completes once the sync
 * server answered, the devices of the identity and the revoke of one, the deletion of the identity, and the link of a
 * device by a QR code (`linkCore.ts`). A restore takes the place of an identity without backup only when it is asked
 * to. It counts every call it gets.
 */
import { WIRE_ERROR_CODE, createIdentityRpc } from '@numen/core-client'
import { createCoreTransport, createLostConnection } from '@numen/core-client/testing'
import { createLinkCore, type LinkCoreOptions } from './linkCore'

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

/** The identity the words of the computer belong to. */
export const COMPUTER_IDENTITY = {
  accountFingerprint: '3F2A 91C0 0000 1111 2222 3333 4444 5555',
  deviceFingerprint: 'AAAA BBBB CCCC DDDD 0000 1111 2222 3333',
} as const

const NEW_IDENTITY = {
  accountFingerprint: '7C1D 0E2B 6666 7777 8888 9999 AAAA BBBB',
  deviceFingerprint: '1234 5678 9ABC DEF0 1234 5678 9ABC DEF0',
} as const

/** The words of the computer that a restore on the phone accepts. */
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

/** The other device of the identity of the phone. */
export const OTHER_DEVICE = { name: 'Studio desktop', fingerprint: '9D9D 8C8C 7B7B 6A6A' } as const

const REMOVAL_PENDING = 1

interface IdentityCoreOptions {
  readonly readsUntilRestored?: number
  readonly isChainOutdated?: boolean
  readonly link?: LinkCoreOptions
  readonly failingCalls?: {
    readonly getIdentity?: number
    readonly generateRecoveryWords?: number
    readonly createIdentity?: number
  }
}

interface Fingerprints {
  readonly accountFingerprint: string
  readonly deviceFingerprint: string
}

export function createIdentityCore(options: IdentityCoreOptions = {}) {
  const calls = {
    getIdentity: 0,
    generateRecoveryWords: 0,
    createIdentity: 0,
    startRestore: 0,
    getRecoveryWords: 0,
    confirmRecoveryWords: 0,
    deleteIdentity: 0,
  }
  const sent = {
    created: [] as string[][],
    restored: [] as { words: string[]; confirmUnmarked: boolean; replaceUnsavedIdentity: boolean }[],
    confirmed: [] as { position: number; word: string }[][],
  }
  let identity: Fingerprints | undefined
  let keptWords: readonly string[] | undefined
  let pendingReads: number | undefined
  let isOtherRevoking = false
  const failing = { getIdentity: 0, generateRecoveryWords: 0, createIdentity: 0, ...options.failingCalls }
  const link = createLinkCore(
    {
      getAccountFingerprint: () => identity?.accountFingerprint,
      join: (accountFingerprint) => {
        identity = { ...COMPUTER_IDENTITY, accountFingerprint }
      },
    },
    options.link,
  )

  const isValid = (words: readonly string[], valid: readonly string[]): boolean =>
    words.length === 12 && words.every((word, index) => word === valid[index])

  const readInfo = (found: Fingerprints) => ({
    ...found,
    deviceName: 'localhost',
    deviceAddedAt: '2026-12-15T10:00:00Z',
    isBackedUp: keptWords === undefined,
  })

  const transport = createCoreTransport({
    identity: {
      ...link.handlers,
      getIdentity: () => {
        calls.getIdentity += 1
        if (calls.getIdentity <= failing.getIdentity) throw createLostConnection('the core stopped')
        if (pendingReads !== undefined) {
          pendingReads -= 1
          if (options.isChainOutdated === true) {
            return { error: WIRE_ERROR_CODE.CHAIN_OUTDATED, detail: 'the server holds no chain' }
          }
          if (pendingReads <= 0) {
            identity = { ...COMPUTER_IDENTITY }
            pendingReads = undefined
          }
        }
        return identity === undefined ? {} : { identity: readInfo(identity) }
      },
      generateRecoveryWords: () => {
        calls.generateRecoveryWords += 1
        if (calls.generateRecoveryWords <= failing.generateRecoveryWords) throw createLostConnection('the core stopped')
        return { words: [...RECOVERY_WORDS] }
      },
      createIdentity: (request) => {
        calls.createIdentity += 1
        sent.created.push([...request.words])
        if (calls.createIdentity <= failing.createIdentity) {
          return { error: WIRE_ERROR_CODE.KEY_STORE_FAILED, detail: 'the keystore is locked' }
        }
        if (!isValid(request.words, RECOVERY_WORDS)) {
          return { error: WIRE_ERROR_CODE.INVALID_WORDS, detail: 'word 1 is not valid' }
        }
        identity = { ...NEW_IDENTITY }
        keptWords = [...request.words]
        return { identity: readInfo(identity) }
      },
      startRestore: (request) => {
        calls.startRestore += 1
        sent.restored.push({
          words: [...request.words],
          confirmUnmarked: request.confirmUnmarked,
          replaceUnsavedIdentity: request.replaceUnsavedIdentity,
        })
        if (!isValid(request.words, COMPUTER_WORDS)) {
          return { error: WIRE_ERROR_CODE.INVALID_WORDS, detail: 'word 1 is not valid' }
        }
        if (identity !== undefined && (keptWords === undefined || !request.replaceUnsavedIdentity)) {
          return { error: WIRE_ERROR_CODE.ALREADY_EXISTS, detail: 'this device has an identity' }
        }
        identity = undefined
        keptWords = undefined
        pendingReads = options.readsUntilRestored ?? 1
        return {}
      },
      getRecoveryWords: () => {
        calls.getRecoveryWords += 1
        return keptWords === undefined
          ? { error: WIRE_ERROR_CODE.NOT_FOUND, detail: 'no recovery words are kept' }
          : { words: [...keptWords] }
      },
      confirmRecoveryWords: (request) => {
        calls.confirmRecoveryWords += 1
        const answers = request.answers.map(({ position, word }) => ({ position, word }))
        sent.confirmed.push(answers)
        const kept = keptWords
        if (kept === undefined) {
          return { error: WIRE_ERROR_CODE.NOT_FOUND, detail: 'no recovery words are kept' }
        }
        const positions = new Set(answers.map(({ position }) => position))
        if (answers.length !== 3 || positions.size !== 3 || [...positions].some((one) => one < 1 || one > 12)) {
          return { error: WIRE_ERROR_CODE.INVALID_WORDS, detail: 'three words at different positions' }
        }
        const wrong = answers.find(
          ({ position, word }) => kept[position - 1] !== word.trim().toLowerCase(),
        )
        if (wrong !== undefined) {
          return { error: WIRE_ERROR_CODE.INVALID_WORDS, detail: `word ${wrong.position}` }
        }
        keptWords = undefined
        return {}
      },
      listDevices: () => {
        if (identity === undefined) {
          return { error: WIRE_ERROR_CODE.NO_IDENTITY, detail: 'this device has no identity' }
        }
        return {
          devices: [
            {
              name: 'Pixel',
              fingerprint: identity.deviceFingerprint,
              addedAt: '2026-12-15T10:00:00Z',
              isThis: true,
            },
            {
              ...OTHER_DEVICE,
              addedAt: '2026-12-01T09:00:00Z',
              removal: isOtherRevoking ? REMOVAL_PENDING : 0,
            },
          ],
        }
      },
      revokeDevice: (request) => {
        if (request.fingerprint === identity?.deviceFingerprint) {
          return {
            error: WIRE_ERROR_CODE.NOT_ALLOWED_THIS_DEVICE,
            detail: 'this device cannot revoke itself',
          }
        }
        if (request.fingerprint !== OTHER_DEVICE.fingerprint) {
          return {
            error: WIRE_ERROR_CODE.NOT_FOUND,
            detail: 'no active device has this fingerprint',
          }
        }
        isOtherRevoking = true
        return {}
      },
      deleteIdentity: () => {
        calls.deleteIdentity += 1
        identity = undefined
        keptWords = undefined
        return {}
      },
    },
  })

  return {
    rpc: createIdentityRpc(transport),
    calls,
    sent,
    getIdentity: () => identity,
    getKeptWords: () => keptWords,
    /** The link calls the core got, and the other device of a link. */
    link,
    /** Makes the next call of `name` fail as a lost connection. */
    failNext: (name: keyof typeof failing): void => {
      failing[name] = calls[name] + 1
    },
  }
}
