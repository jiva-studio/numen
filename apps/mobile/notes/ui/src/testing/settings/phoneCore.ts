/**
 * The core of the phone behind `fetch` for the tests of the whole application: the identity, the settings of the
 * plugins, semantic search, the vaults and the services of Numen Sync, Numen Account and Numen Compute. `hold` keeps
 * the answers back until the test gives them, each as it was when it was asked for. Everything is invented.
 */
import { flushPromises } from '@vue/test-utils'
import { COMPUTER_IDENTITY, OTHER_DEVICE, RECOVERY_WORDS } from '@/shared/testing/identityWire'
import { createRemoteVault, createStatusChange, createWireVault } from '@/shared/testing/syncWire'
import { answerOpenStream } from '@/shared/testing/openStream'
import { createSubscription, PLANS } from './phone'
import { createSettingsAnswer, DEFAULT_SETTINGS } from './phoneSettings'

/** What the native half answers to the start of the core. */
export const STARTED_CORE = {
  port: 45123,
  dir: '/data',
  token: 't0ken',
  syncService: 'test.sync.service',
  accountService: 'test.account.service',
  computeService: 'test.compute.service',
  chatHistoryService: 'test.chat-history.service',
  termsUrl: 'https://example.com/terms',
  privacyUrl: 'https://example.com/privacy',
  computePrivacyUrl: 'https://example.com/compute/privacy',
  subscriptionsUrl: 'https://play.google.com/store/account/subscriptions',
  appVersion: '1.4.0',
} as const

export const PHONE_IDENTITY = {
  accountFingerprint: '3F2A 91C0 7D4E 1B88 5A60 C2F7 0E39 84D1',
  deviceFingerprint: '1234 5678 9ABC DEF0 1234 5678 9ABC DEF0',
  isBackedUp: true,
}

/** A failure as the core and a plugin answer it. */
class Failure {
  constructor(readonly message: string) {}
}

export const NO_NETWORK = new Failure('no network')

/** Answers held back: `stop` answers later requests again, `answer` also gives the held ones. */
export interface Hold {
  stop(): void
  answer(): Promise<void>
  countWaiting(): number
}

interface HoldState {
  readonly methods: readonly string[]
  readonly waiting: (() => void)[]
  isActive: boolean
}

type Identity = typeof PHONE_IDENTITY
type Body = Readonly<Record<string, unknown>>

export interface PhoneCoreState {
  identity: Identity | undefined
  identityFailure?: Failure
  subscription: object | Failure
  plans: object | Failure
  storePurchase: { readonly prepare: () => object; readonly report: (purchaseToken: string) => object }
  restorePurchase: (purchaseToken: string) => object
  usage: object | Failure
  aiPermission: string
  remoteVaults: object | Failure
  isCloudDataDeleted: boolean
  isVaultSynced: boolean
  hasJoinedDevice: boolean
  readonly settings: Record<string, Record<string, unknown>>
}

const createJson = (value: object, status = 200): Response =>
  new Response(JSON.stringify(value), { status, headers: { 'content-type': 'application/json' } })

const createResponse = (value: object): Response =>
  value instanceof Failure
    ? createJson({ code: 'unavailable', message: value.message }, 503)
    : createJson(value)

function createStatusStream(message: object, signal: AbortSignal | null | undefined): Response {
  const body = new ReadableStream<Uint8Array>({
    start: (controller) => {
      controller.enqueue(new TextEncoder().encode(`data: ${JSON.stringify(message)}\n\n`))
      signal?.addEventListener('abort', () =>
        controller.error(new DOMException('The operation was aborted.', 'AbortError')),
      )
    },
  })
  return new Response(body, { headers: { 'content-type': 'text/event-stream' } })
}

function createHandlers(state: PhoneCoreState): Readonly<Partial<Record<string, (body: Body) => object>>> {
  let openId = 'vault-1'
  let version = 1
  return {
    OpenStreamPort: () => ({ port: 45199 }),
    GetVaultState: () => ({ id: openId, name: openId === 'vault-1' ? 'numen' : 'Garden', scan: { isReady: true } }),
    ListVaults: () => ({
      vaults: [
        { id: 'vault-1', name: 'numen', path: '/data/vault' },
        { id: 'vault-2', name: 'Garden', path: '/data/vaults/Garden' },
      ],
    }),
    OpenVault: (body) => {
      openId = String(body['id'])
      return {}
    },
    GetIdentity: () => (state.identity === undefined ? {} : { identity: state.identity }),
    GetRecoveryWords: () => ({ words: RECOVERY_WORDS }),
    ConfirmRecoveryWords: () => {
      if (state.identity) state.identity = { ...state.identity, isBackedUp: true }
      return {}
    },
    DeleteIdentity: () => {
      state.identity = undefined
      return {}
    },
    StartRestore: () => {
      state.identity = { ...COMPUTER_IDENTITY, isBackedUp: true }
      return {}
    },
    ListDevices: () => ({
      devices: [
        { name: 'Pixel 8', fingerprint: PHONE_IDENTITY.deviceFingerprint, addedAt: '2026-12-15T10:00:00Z', isThis: true },
        { ...OTHER_DEVICE, addedAt: '2026-03-12T09:00:00Z' },
        ...(state.hasJoinedDevice
          ? [{ name: 'Studio iMac', fingerprint: '7C21 0A9F 33B8 E412 9D6C 05FA 81E7 2B90', addedAt: '2026-12-22T09:00:00Z' }]
          : []),
      ],
    }),
    GetSettings: () => createSettingsAnswer(state.settings, version),
    WriteSettings: (body) => {
      for (const { keyPath, value } of body['settings'] as { keyPath: [string, ...string[]]; value: string }[]) {
        const [owner, ...rest] = keyPath
        const key = rest.join('.')
        state.settings[owner] = { ...state.settings[owner], [key]: JSON.parse(value) as unknown }
      }
      version += 1
      return { version: String(version) }
    },
    ListVectorRecipes: () => ({
      recipes: [{ recipe: 'compute|e5-large|1024', name: 'Numen Compute', width: 1024, size: '4200000', isCurrent: true }],
    }),
    GetIndexStats: () => ({ vectorCount: '12', chunkCount: '12' }),
    'test.sync.service/ListRemoteVaults': () => state.remoteVaults,
    'test.account.service/GetOrCreateIdentity': (body) => {
      if (state.identityFailure) return state.identityFailure
      if (!body.isReadOnly && !state.identity) state.identity = { ...PHONE_IDENTITY, isBackedUp: false }
      return { isBackedUp: state.identity?.isBackedUp ?? false }
    },
    'test.account.service/GetSubscription': () => state.subscription,
    'test.account.service/ListPlans': () => state.plans,
    'test.account.service/PrepareStorePurchase': () => state.storePurchase.prepare(),
    'test.account.service/ReportStorePurchase': (body) => state.storePurchase.report(String(body['purchaseToken'])),
    'test.account.service/RestoreStorePurchase': (body) => state.restorePurchase(String(body['purchaseToken'])),
    'test.account.service/GetAccountState': () => ({
      hasIdentity: state.identity !== undefined,
      account: 'invented',
      isDeleted: state.isCloudDataDeleted,
    }),
    'test.account.service/DeleteCloudData': () => {
      state.isCloudDataDeleted = true
      return {}
    },
    'test.compute.service/GetUsage': () => state.usage,
    'test.compute.service/GetPermission': () => ({ state: state.aiPermission }),
    'test.compute.service/SetPermission': (body) => {
      state.aiPermission = String(body['state'])
      return {}
    },
  }
}

export function createPhoneCore(overrides: Partial<PhoneCoreState> = {}) {
  const state: PhoneCoreState = {
    identity: PHONE_IDENTITY,
    subscription: createSubscription('active'),
    plans: { plans: PLANS },
    storePurchase: { prepare: () => NO_NETWORK, report: () => NO_NETWORK },
    restorePurchase: () => NO_NETWORK,
    aiPermission: 'allowed',
    usage: { percent: 42, resetsAt: '2027-01-13T21:38:47Z' },
    remoteVaults: { vaults: [createRemoteVault('Recipes')] },
    isCloudDataDeleted: false,
    isVaultSynced: true,
    hasJoinedDevice: false,
    settings: { ...DEFAULT_SETTINGS },
    ...overrides,
  }
  const handlers = createHandlers(state)
  const holds: HoldState[] = []
  const calls: string[] = []
  const requests: { readonly method: string; readonly body: Body }[] = []

  const getResponse = (name: string, body: Body, signal: AbortSignal | null | undefined): Response => {
    const method = name.split('/').pop() ?? ''
    if (method === 'WatchStatus') {
      const vault = createWireVault({ id: 'vault-1', state: state.isVaultSynced ? 'connected' : 'notConnected' })
      return createStatusStream(createStatusChange({ vaults: [vault] }), signal)
    }
    if (method.startsWith('Watch')) return answerOpenStream(signal ?? new AbortController().signal)
    return createResponse((handlers[name] ?? handlers[method])?.(body) ?? {})
  }

  const fetchCore = async (input: RequestInfo | URL, init?: RequestInit): Promise<Response> => {
    const request = input instanceof Request ? input : new Request(String(input), init)
    const name = request.url.split('/').slice(-2).join('/')
    calls.push(name)
    const text = name.includes('/Watch') ? '' : await request.text()
    const body = (text === '' ? {} : JSON.parse(text)) as Body
    const method = name.split('/').pop() ?? ''
    requests.push({ method, body })
    const response = getResponse(name, body, init?.signal ?? request.signal)
    const hold = holds.find((one) => one.isActive && (one.methods.length === 0 || one.methods.includes(method)))
    if (hold === undefined) return response
    return new Promise((resolve) => hold.waiting.push(() => resolve(response)))
  }

  return {
    state,
    fetch: fetchCore,
    /** How many times a method was called, named with its service or alone. */
    countCalls: (name: string): number => calls.filter((one) => one === name || one.endsWith(`/${name}`)).length,
    /** The bodies of the calls of a method, in their order. */
    getRequests: (method: string): readonly Body[] => requests.filter((one) => one.method === method).map((one) => one.body),
    /** Holds back the answers of the methods, of every method when none is named. */
    hold: (...methods: string[]): Hold => {
      const hold: HoldState = { methods, waiting: [], isActive: true }
      holds.push(hold)
      return {
        stop: () => {
          hold.isActive = false
        },
        answer: async () => {
          hold.isActive = false
          for (const give of hold.waiting.splice(0)) give()
          await flushPromises()
        },
        countWaiting: () => hold.waiting.length,
      }
    },
  }
}

export type PhoneCore = ReturnType<typeof createPhoneCore>
