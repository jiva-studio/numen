/**
 * The IdentityService of the core, in memory, behind the real identity client: the words it makes, the identity it
 * keeps and a restore that completes once the sync server answered. It counts every call it gets.
 */
import { WIRE_ERROR_CODE, createIdentityRpc } from '@numen/core-client'
import { createCoreTransport, createLostConnection } from '@numen/core-client/testing'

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

interface IdentityCoreOptions {
  readonly readsUntilRestored?: number
  readonly isChainOutdated?: boolean
  readonly failingCalls?: {
    readonly getIdentity?: number
    readonly generateRecoveryWords?: number
    readonly createIdentity?: number
  }
}

export function createIdentityCore(options: IdentityCoreOptions = {}) {
  const calls = { getIdentity: 0, generateRecoveryWords: 0, createIdentity: 0, startRestore: 0 }
  const sent = {
    created: [] as string[][],
    restored: [] as { words: string[]; confirmUnmarked: boolean }[],
  }
  let identity: { accountFingerprint: string; deviceFingerprint: string } | undefined
  let pendingReads: number | undefined
  const failing = { getIdentity: 0, generateRecoveryWords: 0, createIdentity: 0, ...options.failingCalls }

  const isValid = (words: readonly string[], valid: readonly string[]): boolean =>
    words.length === 12 && words.every((word, index) => word === valid[index])

  const transport = createCoreTransport({
    identity: {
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
        return identity === undefined
          ? {}
          : {
              identity: {
                ...identity,
                deviceName: 'localhost',
                deviceAddedAt: '2026-12-15T10:00:00Z',
              },
            }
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
        return {
          identity: { ...identity, deviceName: 'localhost', deviceAddedAt: '2026-12-15T10:00:00Z' },
        }
      },
      startRestore: (request) => {
        calls.startRestore += 1
        sent.restored.push({ words: [...request.words], confirmUnmarked: request.confirmUnmarked })
        if (!isValid(request.words, COMPUTER_WORDS)) {
          return { error: WIRE_ERROR_CODE.INVALID_WORDS, detail: 'word 1 is not valid' }
        }
        pendingReads = options.readsUntilRestored ?? 1
        return {}
      },
    },
  })

  return {
    rpc: createIdentityRpc(transport),
    calls,
    sent,
    getIdentity: () => identity,
  }
}
