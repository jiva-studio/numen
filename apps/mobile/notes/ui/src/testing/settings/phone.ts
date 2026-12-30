/**
 * A phone for the stories of the settings: the core kept in memory behind the real clients. It keeps the identity and
 * its recovery words, the settings the plugins of the phone declare, semantic search and its vectors; the services of
 * Numen Sync and Numen Account answer through the plugin service as the core forwards them. Everything is invented.
 */
import { createChatSettingsApi } from '@/features/agent-chat'
import { useAppLanguage } from '@/features/app-language'
import { useTabTransition } from '@/features/tab-transition'
import { createIdentityApi } from '@/entities/identity'
import { createSearchSettingsApi } from '@/entities/semantic-search'
import { createSyncApi, createVaultSync, createSyncedData } from '@/entities/synced-vault'
import type { Vault } from '@/entities/vault'
import { createAiPermissionApi, type AiPermissionState } from '@/entities/ai-permission'
import { createCloudDataApi } from '@/entities/cloud-data'
import { createUsageApi, type Usage } from '@/entities/usage'
import { createSubscriptionApi, type StoreName } from '@/entities/subscription'
import { createSettingsState } from '@/features/settings-state'
import type { SettingsApis } from '@/pages/settings'
import { createPluginCaller } from '@/shared/api/pluginService'
import type { RecoveryWordsApi } from '@/shared/api/recoveryWords'
import type { IdentityAnswers } from '@/shared/testing/identityWire'
import { createMemoryStorage } from '@/shared/testing/memoryStorage'
import { createPluginFetch, waitForStream } from '@/shared/testing/pluginFetch'
import {
  PHONE_VAULT_ID,
  SYNC_SERVICE,
  createRemoteVault,
  createStatusChange,
} from '@/shared/testing/syncWire'
import { browserTimer } from '@numen/mobile-ui'
import { markRaw, shallowRef } from 'vue'
import { createHistoryDataApi } from '@/features/history-data'
import { createStoryHistoryData } from './historyData'
import { createStoryHealth, type StoryHealthItem } from '../health'
import StoryPlexPreview from './StoryPlexPreview.vue'
import { createPermissionAnswers, POLICY_URL } from '../aiPermission'
import { getStoryNow, NO_IDENTITY } from '../usage'
import type { MemoryStoreSetup } from './memoryStore'
import { createStoryPurchases } from './storyPurchases'
import { createPhoneVaults, createWiredStatus } from './phoneVaults'
import { createPluginSettings } from './pluginSettings'
import { CHAT_HISTORY_SERVICE, createStoryChats } from './chatSettings'
import { createStoryIdentity } from './identityCore'
import { createStorySearch } from './searchCore'
import { reportFailure, runInBackground, type ScannerCamera } from '@numen/ui'

const GB = 2 ** 30

const listStoreProducts = (size: string, period: 'monthly' | 'yearly') => [
  { store: 'googlePlay', productId: size, basePlanId: period },
  { store: 'appStore', productId: `numen_${size}_${period}`, basePlanId: '' },
]

/** The plans the account server sells: three sizes, by the month and by the year. */
export const PLANS = [
  { id: 'light-month', name: 'Light', quotaBytes: 2 * GB, usageMultiple: 1, priceCents: 500, currency: 'USD', period: 'month', storeProducts: listStoreProducts('light', 'monthly') },
  { id: 'plus-month', name: 'Plus', quotaBytes: 20 * GB, usageMultiple: 5, priceCents: 1200, currency: 'USD', period: 'month', storeProducts: listStoreProducts('plus', 'monthly') },
  { id: 'max-month', name: 'Max', quotaBytes: 100 * GB, usageMultiple: 10, priceCents: 2500, currency: 'USD', period: 'month', storeProducts: listStoreProducts('max', 'monthly') },
  { id: 'ultra-month', name: 'Ultra', quotaBytes: 250 * GB, usageMultiple: 20, priceCents: 5000, currency: 'USD', period: 'month', storeProducts: listStoreProducts('ultra', 'monthly') },
  { id: 'light-year', name: 'Light', quotaBytes: 2 * GB, usageMultiple: 1, priceCents: 4800, currency: 'USD', period: 'year', storeProducts: listStoreProducts('light', 'yearly') },
  { id: 'plus-year', name: 'Plus', quotaBytes: 20 * GB, usageMultiple: 5, priceCents: 12000, currency: 'USD', period: 'year', storeProducts: listStoreProducts('plus', 'yearly') },
  { id: 'max-year', name: 'Max', quotaBytes: 100 * GB, usageMultiple: 10, priceCents: 24000, currency: 'USD', period: 'year', storeProducts: listStoreProducts('max', 'yearly') },
  { id: 'ultra-year', name: 'Ultra', quotaBytes: 250 * GB, usageMultiple: 20, priceCents: 48000, currency: 'USD', period: 'year', storeProducts: listStoreProducts('ultra', 'yearly') },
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
 * What a story starts the phone with; with `hasNoSyncedVault` no vault of the phone is synced; `answers` replace the
 * answers of the plugin service, by method, and `identity` those of the identity calls of the core; `hasJoinedDevice`
 * adds a device that joined the identity yesterday. A call of a method `unansweredMethods` names gets no answer, and
 * the actions in `failingActions` do not work. `play` is what the store of the phone sells and what its account pays for,
 * and `storeName` is that store, Google Play when none is given.
 */
export interface PhoneSetup {
  readonly hasIdentity?: boolean
  readonly isBackedUp?: boolean
  readonly subscription?: ReturnType<typeof createSubscription>
  readonly isConnected?: boolean
  readonly hasNoSyncedVault?: boolean
  readonly answers?: Parameters<typeof createPluginFetch>[0]
  readonly identity?: IdentityAnswers
  readonly words?: RecoveryWordsApi
  readonly camera?: ScannerCamera
  readonly themes?: SettingsApis['themes']
  readonly hasJoinedDevice?: boolean
  readonly usage?: Usage
  readonly aiPermission?: AiPermissionState
  readonly health?: readonly StoryHealthItem[]
  readonly play?: MemoryStoreSetup
  readonly storeName?: StoreName
  readonly unansweredMethods?: readonly string[]
  readonly failingActions?: readonly ('writeSettings' | 'deleteChats' | 'deleteHistory')[]
}

/** The phone of a story, with the APIs the settings screen takes and what a story can change while it runs. */
export function createSettingsPhone(setup: PhoneSetup = {}) {
  const { failingActions = [], storeName = 'googlePlay' } = setup
  const identity = createStoryIdentity({
    hasIdentity: setup.hasIdentity !== false,
    isBackedUp: setup.isBackedUp !== false,
    hasJoinedDevice: setup.hasJoinedDevice === true,
    answers: setup.identity,
  })
  const reloads: (() => void)[] = []
  const identityApi = createIdentityApi(identity.rpc, () => {
    for (const reload of reloads) reload()
  })
  const subscription = setup.subscription ?? createSubscription('active')
  const account = { isDeleted: false }
  const vaults = createPhoneVaults()
  const isConnected = setup.isConnected !== false && setup.hasNoSyncedVault !== true
  const status = createWiredStatus(isConnected, setup.hasNoSyncedVault)
  const chat = createStoryChats(failingActions.includes('deleteChats'))
  const history = createStoryHistoryData(failingActions.includes('deleteHistory'))
  const plugin = createPluginFetch({
    ...chat.answers,
    ListRemoteVaults: () => ({
      vaults: [
        createRemoteVault('Garden', isConnected && vaults.vaults.some((one) => one.name === 'Garden')),
        ...['Recipes', 'Work', 'Reading'].map((name) => createRemoteVault(name, vaults.vaults.some((one) => one.name === name))),
      ],
    }),
    PreviewConnect: { differCount: 0 },
    ListVaults: () => ({ vaults: status.vaults }),
    ConnectVault: (body: unknown) => status.connect(body),
    GetSubscription: () => subscription,
    GetAccountState: () => ({ hasIdentity: setup.hasIdentity !== false, account: 'invented', isDeleted: account.isDeleted }),
    DeleteCloudData: () => {
      account.isDeleted = true
      return {}
    },
    ListPlans: { plans: PLANS },
    ListSyncedData: { entries: [] },
    SetSyncedData: {},
    GetUsage: () => setup.usage ?? NO_IDENTITY,
    ...createPermissionAnswers(setup.aiPermission),
    ...setup.answers,
  }, setup.unansweredMethods)
  const plugins = createPluginCaller('http://127.0.0.1:41234', 't0ken', plugin.fetch)
  const storage = createMemoryStorage()
  const opened: string[] = []
  const openLink = (url: string): void => {
    opened.push(url)
  }
  const shown: Vault[] = []
  const renamed: Vault[] = []
  const settings = createPluginSettings(failingActions.includes('writeSettings'))
  const search = createSearchSettingsApi(createStorySearch())
  const sync = createSyncApi(plugins, SYNC_SERVICE, () => PHONE_VAULT_ID)
  const subscriptionApi = createSubscriptionApi(plugins, 'test.account.service', { storage, identity: identityApi, storeName })
  reloads.push(() => subscriptionApi.reloadForIdentity())
  const usage = createUsageApi(plugins, 'test.compute.service', { storage, identity: identityApi, getNow: getStoryNow })
  const aiPermission = createAiPermissionApi(plugins, 'test.compute.service', POLICY_URL)
  runInBackground(aiPermission.load(), reportFailure)
  const apis: SettingsApis = {
    state: createSettingsState({ identity: identityApi, vaults: vaults.api, settings, search, storage }),
    identity: identityApi,
    sync,
    vaultSync: createVaultSync(sync, storage),
    syncedData: createSyncedData(sync),
    vaults: vaults.api,
    words: setup.words ?? {
      checkScreenLock: () => Promise.resolve({ ok: true, value: true }),
      share: () => Promise.resolve({ ok: true, value: undefined }),
      copy: () => Promise.resolve({ ok: true, value: undefined }),
    },
    settings,
    chatSettings: createChatSettingsApi({ plugins, service: CHAT_HISTORY_SERVICE, vaults: vaults.api, data: chat.data }),
    historyData: createHistoryDataApi({ vaults: vaults.api, data: history.data }),
    subscription: subscriptionApi,
    purchases: createStoryPurchases(
      { plugins, subscription: subscriptionApi, usage },
      { subscriptionsUrl: 'https://example.com/subscriptions', openLink, storeName },
      setup.play,
    ),
    chosenPlan: shallowRef(null),
    usage,
    aiPermission,
    health: createStoryHealth(setup.health ?? []),
    cloudData: createCloudDataApi(plugins, 'test.account.service'),
    search,
    timer: browserTimer,
    tabTransition: useTabTransition(storage),
    appLanguage: useAppLanguage(storage),
    themes: setup.themes,
    previews: { plex: markRaw(StoryPlexPreview) },
    openLink,
    onVaultOpen: (vault) => shown.push(vault),
    onVaultRename: (vault) => renamed.push(vault),
    legal: { terms: 'https://example.com/terms', privacy: 'https://example.com/privacy' },
    ...(setup.camera === undefined ? {} : { camera: setup.camera }),
  }
  waitForStream(plugin)
    .then((stream) => {
      status.stream = stream
      stream.send(createStatusChange({ vaults: status.vaults }))
    })
    .catch(() => undefined)
  return { apis, opened, shown, renamed, plugin, core: identity, deletedHistories: history.deleted }
}
