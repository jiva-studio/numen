/**
 * A phone for the stories of the settings: the core kept in memory behind the real clients. It keeps the identity and
 * its recovery words, the settings the plugins of the phone declare, semantic search and its vectors; the services of
 * Numen Sync and Numen Account answer through the plugin service as the core forwards them. Everything is invented.
 */
import { useDictationLanguage } from '@/features/dictation'
import { createChatSettingsApi } from '@/features/agent-chat'
import { useTabTransition } from '@/features/tab-transition'
import { createIdentityApi } from '@/entities/identity'
import { createSearchSettingsApi } from '@/entities/semantic-search'
import { createSyncApi } from '@/entities/synced-vault'
import type { Vault } from '@/entities/vault'
import { createCloudDataApi } from '@/entities/cloud-data'
import { createUsageApi, type Usage } from '@/entities/usage'
import { createSubscriptionApi } from '@/entities/subscription'
import { createSettingsState } from '@/features/settings-state'
import type { SettingsApis } from '@/pages/settings'
import { createPluginCaller } from '@/shared/api/pluginService'
import type { RecoveryWordsApi } from '@/shared/api/recoveryWords'
import { createIdentityCore } from '@/shared/testing/identityCore'
import { COMPUTER_IDENTITY, RECOVERY_WORDS } from '@/shared/testing/identityWire'
import { createMemoryStorage } from '@/shared/testing/memoryStorage'
import { createPluginFetch, waitForStream } from '@/shared/testing/pluginFetch'
import { createSearchCore } from '@/shared/testing/searchCore'
import {
  PHONE_VAULT_ID,
  SYNC_SERVICE,
  createRemoteVault,
  createStatusChange,
} from '@/shared/testing/syncWire'
import { browserTimer } from '@numen/mobile-ui'
import { markRaw } from 'vue'
import { createStoryHealth, type StoryHealthItem } from '../health'
import StoryPlexPreview from './StoryPlexPreview.vue'
import { getStoryNow, NO_IDENTITY } from '../usage'
import { createStoryPurchases, type PlayStoreSetup } from './playStore'
import { createPhoneVaults, createWiredStatus } from './phoneVaults'
import { createPluginSettings } from './pluginSettings'
import { CHAT_HISTORY_SERVICE, createStoryChats } from './chatSettings'
import { getNow, type ScannerCamera } from '@numen/ui'

const GB = 2 ** 30
const DAY_MS = 24 * 60 * 60 * 1000

/** The plans the account server sells: three sizes, by the month and by the year. */
export const PLANS = [
  { id: 'light-month', name: 'Light', quotaBytes: 2 * GB, usageMultiple: 1, priceCents: 500, currency: 'USD', period: 'month', storeProducts: [{ store: 'googlePlay', productId: 'light', basePlanId: 'monthly' }] },
  { id: 'plus-month', name: 'Plus', quotaBytes: 20 * GB, usageMultiple: 5, priceCents: 1200, currency: 'USD', period: 'month', storeProducts: [{ store: 'googlePlay', productId: 'plus', basePlanId: 'monthly' }] },
  { id: 'max-month', name: 'Max', quotaBytes: 100 * GB, usageMultiple: 10, priceCents: 2500, currency: 'USD', period: 'month', storeProducts: [{ store: 'googlePlay', productId: 'max', basePlanId: 'monthly' }] },
  { id: 'ultra-month', name: 'Ultra', quotaBytes: 250 * GB, usageMultiple: 20, priceCents: 5000, currency: 'USD', period: 'month', storeProducts: [{ store: 'googlePlay', productId: 'ultra', basePlanId: 'monthly' }] },
  { id: 'light-year', name: 'Light', quotaBytes: 2 * GB, usageMultiple: 1, priceCents: 4800, currency: 'USD', period: 'year', storeProducts: [{ store: 'googlePlay', productId: 'light', basePlanId: 'yearly' }] },
  { id: 'plus-year', name: 'Plus', quotaBytes: 20 * GB, usageMultiple: 5, priceCents: 12000, currency: 'USD', period: 'year', storeProducts: [{ store: 'googlePlay', productId: 'plus', basePlanId: 'yearly' }] },
  { id: 'max-year', name: 'Max', quotaBytes: 100 * GB, usageMultiple: 10, priceCents: 24000, currency: 'USD', period: 'year', storeProducts: [{ store: 'googlePlay', productId: 'max', basePlanId: 'yearly' }] },
  { id: 'ultra-year', name: 'Ultra', quotaBytes: 250 * GB, usageMultiple: 20, priceCents: 48000, currency: 'USD', period: 'year', storeProducts: [{ store: 'googlePlay', productId: 'ultra', basePlanId: 'yearly' }] },
] as const

/** The subscription of the identity as the account server answers it. */
export function createSubscription(phase: 'none' | 'active' | 'grace' | 'readOnly', isCanceled = false) {
  return {
    hasIdentity: true,
    isChosen: true,
    phase,
    periodEndAt: '2027-03-12T00:00:00Z',
    writesEndAt: '2027-01-04T00:00:00Z',
    deleteAt: '2027-04-12T00:00:00Z',
    plan: phase === 'none' ? '' : 'plus-year',
    quotaBytes: phase === 'none' ? 0 : 20 * GB,
    usedBytes: phase === 'none' ? 0 : 12.4 * GB,
    isCanceled,
  }
}

/**
 * What a story starts the phone with; `answers` replace the answers of the plugin service, by method; `hasJoinedDevice`
 * adds a device that joined the identity yesterday. A call of a method `unansweredMethods` names
 * gets no answer, and the actions in `failingActions` do not work. `play` is what Google Play sells and what its account pays for. The computer the phone links with offers the identity of the computer.
 */
export interface PhoneSetup {
  readonly hasIdentity?: boolean
  readonly isBackedUp?: boolean
  readonly subscription?: ReturnType<typeof createSubscription>
  readonly isConnected?: boolean
  readonly answers?: Parameters<typeof createPluginFetch>[0]
  readonly words?: RecoveryWordsApi
  readonly camera?: ScannerCamera
  readonly themes?: SettingsApis['themes']
  readonly hasJoinedDevice?: boolean
  readonly usage?: Usage
  readonly health?: readonly StoryHealthItem[]
  readonly play?: PlayStoreSetup
  readonly unansweredMethods?: readonly string[]
  readonly failingActions?: readonly ('revokeDevice' | 'writeSettings' | 'deleteChats')[]
}

async function createStoryIdentity(api: ReturnType<typeof createIdentityApi>, isBackedUp: boolean): Promise<void> {
  await api.createIdentity(RECOVERY_WORDS)
  if (!isBackedUp) return
  await api.backup.confirmWords([1, 2, 3].map((position) => ({ position, word: RECOVERY_WORDS[position - 1] ?? '' })))
}

/** The phone of a story, with the APIs the settings screen takes and what a story can change while it runs. */
export async function createSettingsPhone(setup: PhoneSetup = {}) {
  const { failingActions = [] } = setup
  const identity = createIdentityCore({
    link: { offeredAccount: COMPUTER_IDENTITY.accountFingerprint },
    isRevokeRaced: failingActions.includes('revokeDevice'),
  })
  const reloads: (() => void)[] = []
  const identityApi = createIdentityApi(identity.rpc, () => {
    for (const reload of reloads) reload()
  })
  if (setup.hasIdentity !== false) await createStoryIdentity(identityApi, setup.isBackedUp !== false)
  if (setup.hasJoinedDevice === true) {
    identity.addDevice({
      name: 'Studio iMac',
      fingerprint: '7C21 0A9F 33B8 E412 9D6C 05FA 81E7 2B90',
      addedAt: new Date(getNow() - DAY_MS).toISOString(),
    })
  }
  const subscription = setup.subscription ?? createSubscription('active')
  const account = { isDeleted: false }
  const vaults = createPhoneVaults()
  const status = createWiredStatus(setup.isConnected !== false)
  const chat = createStoryChats(failingActions.includes('deleteChats'))
  const plugin = createPluginFetch({
    ...chat.answers,
    ListRemoteVaults: () => ({
      vaults: [
        createRemoteVault('Garden', setup.isConnected !== false && vaults.vaults.some((one) => one.name === 'Garden')),
        ...['Recipes', 'Work', 'Reading'].map((name) => createRemoteVault(name, vaults.vaults.some((one) => one.name === name))),
      ],
    }),
    PreviewConnect: { differCount: 0 },
    ConnectVault: (body: unknown) => status.connect(body),
    GetSubscription: () => subscription,
    GetAccountState: () => ({ hasIdentity: setup.hasIdentity !== false, account: 'invented', isDeleted: account.isDeleted }),
    DeleteCloudData: () => {
      account.isDeleted = true
      return {}
    },
    ListPlans: { plans: PLANS },
    GetUsage: () => setup.usage ?? NO_IDENTITY,
    ...setup.answers,
  }, setup.unansweredMethods)
  const plugins = createPluginCaller('http://127.0.0.1:41234', 't0ken', plugin.fetch)
  const storage = createMemoryStorage()
  const opened: string[] = []
  const shown: Vault[] = []
  const settings = createPluginSettings(failingActions.includes('writeSettings'))
  const search = createSearchSettingsApi(
    createSearchCore({ settings: { enabled: true }, oldRecipeName: 'E5 small' }).clients,
  )
  const subscriptionApi = createSubscriptionApi(plugins, 'test.account.service', { storage, identity: identityApi })
  reloads.push(() => subscriptionApi.reloadForIdentity())
  const usage = createUsageApi(plugins, 'test.compute.service', { storage, identity: identityApi, getNow: getStoryNow })
  const apis: SettingsApis = {
    state: createSettingsState({ identity: identityApi, vaults: vaults.api, settings, search, storage }),
    identity: identityApi,
    sync: createSyncApi(plugins, SYNC_SERVICE, () => PHONE_VAULT_ID),
    vaults: vaults.api,
    words: setup.words ?? {
      checkScreenLock: () => Promise.resolve({ ok: true, value: true }),
      share: () => Promise.resolve({ ok: true, value: undefined }),
      copy: () => Promise.resolve({ ok: true, value: undefined }),
    },
    settings,
    chatSettings: createChatSettingsApi({ plugins, service: CHAT_HISTORY_SERVICE, vaults: vaults.api, data: chat.data }),
    subscription: subscriptionApi,
    purchases: createStoryPurchases({ plugins, subscription: subscriptionApi, usage }, setup.play),
    usage,
    health: createStoryHealth(setup.health ?? []),
    cloudData: createCloudDataApi(plugins, 'test.account.service'),
    search,
    timer: browserTimer,
    language: useDictationLanguage(storage),
    tabTransition: useTabTransition(storage),
    themes: setup.themes,
    previews: { plex: markRaw(StoryPlexPreview) },
    openLink: (url) => opened.push(url),
    onVaultOpen: (vault) => shown.push(vault),
    legal: { terms: 'https://example.com/terms', privacy: 'https://example.com/privacy' },
    subscriptionsUrl: 'https://example.com/subscriptions',
    ...(setup.camera === undefined ? {} : { camera: setup.camera }),
  }
  waitForStream(plugin)
    .then((stream) => {
      status.stream = stream
      stream.send(createStatusChange({ vaults: status.vaults }))
    })
    .catch(() => undefined)
  return { apis, opened, shown, plugin, core: identity }
}
