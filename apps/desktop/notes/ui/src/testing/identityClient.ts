/** An identity client of the core that refuses every call; a test overrides the calls it needs. */
import type {
  AccountClient,
  BackupClient,
  DevicesClient,
  IdentityFailure,
  LinkClient,
  LinkInfo,
} from '@numen/core-client'
import type { Result } from '@numen/result'
import {
  createAccountApi,
  createBackupApi,
  createDevicesApi,
  createDeviceLinkApi,
  createIdentityChangesApi,
  type DeviceInfo,
  type IdentityApi,
} from '@/entities/identity'

const asDone = (): Result<undefined, IdentityFailure> => ({ ok: true, value: undefined })
const asRefused = (): Result<never, IdentityFailure> => ({
  ok: false,
  error: { error: 'noLink', message: 'No link.' },
})

/** A watch of the identity that reports no change and ends when `signal` aborts. */
async function* waitForAbort(signal: AbortSignal): AsyncGenerator<void> {
  await new Promise((resolve) => signal.addEventListener('abort', resolve, { once: true }))
  yield* []
}

export type IdentityCalls = AccountClient & LinkClient & DevicesClient & BackupClient

export const createIdentityClient = (overrides: Partial<IdentityCalls> = {}): IdentityCalls => ({
  get: () => Promise.resolve({ ok: true, value: undefined }),
  watch: (signal) => waitForAbort(signal),
  generateWords: () => Promise.resolve([]),
  create: () => Promise.resolve(asRefused()),
  startRestore: () => Promise.resolve(asRefused()),
  delete: () => Promise.resolve(),
  saveKit: () => Promise.resolve(asRefused()),
  startRestoreFromKit: () => Promise.resolve(asRefused()),
  startLink: () => Promise.resolve(asRefused()),
  getLink: () => Promise.resolve(asRefused()),
  decideLink: () => Promise.resolve(asDone()),
  confirmJoin: () => Promise.resolve(asDone()),
  cancelLink: () => Promise.resolve(asDone()),
  listDevices: () => Promise.resolve({ ok: true, value: [] }),
  revokeDevice: () => Promise.resolve(asDone()),
  getWords: () => Promise.resolve(asRefused()),
  confirmWords: () => Promise.resolve(asRefused()),
  ...overrides,
})

/** A link in the phase and with the fields the test gives; the rest is empty. */
export const createLinkInfo = (overrides: Partial<LinkInfo> = {}): LinkInfo => ({
  phase: 'waitingForPeer',
  mode: 'show',
  role: 'host',
  qrText: 'numen://link?v=1&c=AAAA&k=BBBB&s=CCCC',
  peerName: '',
  peerFingerprint: '',
  accountFingerprint: '3F2A 91C0 0000 1111 2222 3333 4444 5555',
  reason: undefined,
  deviceName: 'Laptop',
  deviceFingerprint: 'AAAA BBBB CCCC DDDD 0000 1111 2222 3333',
  ...overrides,
})

export const createDeviceInfo = (overrides: Partial<DeviceInfo> = {}): DeviceInfo => ({
  name: 'Laptop',
  fingerprint: 'AAAA BBBB CCCC DDDD 0000 1111 2222 3333',
  addedAt: '2026-11-22T12:00:00Z',
  isThis: true,
  isRevoked: false,
  removal: 'none',
  removalDetail: '',
  ...overrides,
})

/** The calls of the identity over a client of the core. */
export const wrapIdentityClient = (client: IdentityCalls): IdentityApi => ({
  account: createAccountApi(client),
  link: createDeviceLinkApi(client),
  devices: createDevicesApi(client),
  backup: createBackupApi(client),
  changes: createIdentityChangesApi(client),
})
