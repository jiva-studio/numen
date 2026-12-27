/**
 * The calls of the identity the phone makes: reading it, making recovery words, creating the identity from them,
 * starting a restore from the words of another device, deleting it from the phone; its backup (`backup`), the link of a
 * device to it by a QR code (`link`) and its devices (`devices`).
 */
import { createWordsAccountClient, type IdentityInfo } from '@numen/core-client'
import { asFailure, asValue, type Result } from '@numen/result'
import type { MobileClients } from '@/shared/api/clients'
import { formatCallClause } from '@/shared/api/errors'
import type { PhoneIdentity } from '../lib/identity'
import { type BackupApi, createBackupApi } from './backup'
import { runChange } from './change'
import { createDevicesApi, type DevicesApi } from './devices'
import { describeFailure, formatFailureClause, runCall } from './failure'
import { createLinkApi, type LinkApi } from './link'

export interface IdentityApi {
  /** The identity of the phone, or undefined while it has none. */
  getIdentity(): Promise<Result<PhoneIdentity | undefined, string>>
  generateWords(): Promise<Result<readonly string[], string>>
  createIdentity(words: readonly string[]): Promise<Result<PhoneIdentity, string>>
  /**
   * Restores the identity of the words, in place of an identity of the phone without backup; the core writes it at
   * once. Gives 'invalidWords', and writes nothing, when the words are not of an identity.
   */
  startRestore(words: readonly string[]): Promise<Result<'invalidWords' | undefined, string>>
  /** Deletes the identity from the phone: its keys and its chain. */
  delete(): Promise<Result<undefined, string>>
  readonly backup: BackupApi
  readonly link: LinkApi
  readonly devices: DevicesApi
}

const readIdentity = (info: IdentityInfo): PhoneIdentity => ({
  accountFingerprint: info.accountFingerprint,
  deviceFingerprint: info.deviceFingerprint,
  isBackedUp: info.isBackedUp,
})

/** The calls of the identity over the core. `onChange` runs after each call that may change which identity the phone has. */
export function createIdentityApi(
  rpc: MobileClients['identity'],
  onChange: () => void = () => undefined,
): IdentityApi {
  const account = createWordsAccountClient(rpc)
  return {
    getIdentity: () =>
      runCall(async () => {
        const found = await account.get()
        if (!found.ok) return asFailure(describeFailure(found.error))
        return asValue(found.value === undefined ? undefined : readIdentity(found.value))
      }),
    generateWords: () =>
      runCall(async () => asValue(await account.generateWords()), formatCallClause),
    createIdentity: (words) =>
      runChange(
        onChange,
        async () => {
          const created = await account.create(words)
          return created.ok
            ? asValue(readIdentity(created.value))
            : asFailure(formatFailureClause(created.error))
        },
        formatCallClause,
      ),
    startRestore: (words) =>
      runChange(
        onChange,
        async () => {
          const started = await account.startRestore(words, false, true)
          if (started.ok) return asValue(undefined)
          return started.error.error === 'invalidWords'
            ? asValue('invalidWords')
            : asFailure(formatFailureClause(started.error))
        },
        formatCallClause,
      ),
    delete: () =>
      runChange(
        () => undefined,
        async () => {
          await account.delete()
          return asValue(undefined)
        },
        formatCallClause,
      ),
    backup: createBackupApi(rpc),
    link: createLinkApi(rpc, onChange),
    devices: createDevicesApi(rpc),
  }
}
