/**
 * A phone for the stories of the settings: the core held in memory behind the real clients. It keeps the identity and
 * its recovery words, the settings the plugins of the phone declare, semantic search and its vectors; the services of
 * Numen Sync and Numen Account answer through the plugin service as the core forwards them. Everything is invented.
 */
import { createSettingsRpc } from '@numen/core-client'
import { createCoreTransport } from '@numen/core-client/testing'
import { useDictationLanguage } from '@/features/dictation'
import { useTabTransition } from '@/features/tab-transition'
import { createIdentityApi } from '@/entities/identity'
import { createSearchSettingsApi } from '@/entities/semantic-search'
import { createSyncApi } from '@/entities/synced-vault'
import type { Vault, VaultApi } from '@/entities/vault'
import { createPluginSettingsApi } from '@/entities/plugin-settings'
import { createSubscriptionApi } from '@/entities/subscription'
import { createThemeChoice, type SettingsApis, type ThemeChoice } from '@/pages/settings'
import { createPluginCaller } from '@/shared/api/pluginService'
import type { RecoveryWordsApi } from '@/shared/api/recoveryWords'
import { COMPUTER_IDENTITY, RECOVERY_WORDS, createIdentityCore } from '@/shared/testing/identityCore'
import { createMemoryStorage } from '@/shared/testing/memoryStorage'
import { createPluginFetch, waitForStream } from '@/shared/testing/pluginFetch'
import { createSearchCore } from '@/shared/testing/searchCore'
import {
  PHONE_VAULT_ID,
  SYNC_SERVICE,
  createRemoteVault,
  createStatusChange,
  createWireVault,
} from '@/shared/testing/syncWire'
import { browserTimer } from '@numen/mobile-ui'
import { markRaw } from 'vue'
import StoryPlexPreview from './StoryPlexPreview.vue'
import { asFailure, asValue, type Result } from '@numen/result'
import type { ScannerCamera } from '@numen/ui'

const GB = 2 ** 30

/** The settings the plugins of the phone declare, as their manifests do. */
const DECLARING = [
  {
    id: 'md.numen.sync',
    name: 'Numen Sync',
    settings: [
      { key: 'downloadOnDemand', type: 'boolean', title: 'Keep big files in the cloud', description: 'Downloads a big file only when you open it', value: true },
      { key: 'syncIntervalSeconds', type: 'number', title: 'Sync interval', description: 'Seconds between checks while the server is not heard', value: 60 },
      { key: 'removalDelaySeconds', type: 'number', title: 'Removal delay', description: 'How long a removed file is watched before the removal is sent', value: 86_400 },
    ],
  },
  {
    id: 'md.numen.views.plex.graph',
    name: 'Plex Graph',
    settings: [
      { key: 'references', type: 'enum', title: 'References', description: 'Notes linked in the text, by direction', value: 'both' },
      { key: 'activateCreated', type: 'boolean', title: 'Activate a created note', description: 'Make a note active after it is created in the plex', value: true },
      { key: 'activateLinked', type: 'boolean', title: 'Activate a linked note', description: 'Make a note active after a link to it is created in the plex', value: false },
      { key: 'showPills', type: 'boolean', title: 'Pill background', description: 'Draw a pill behind each title', value: true },
      { key: 'alignToGrid', type: 'boolean', title: 'Align notes to a grid', description: 'Keep the notes of a side in rows, whatever views they carry', value: false },
      { key: 'lineThickness', type: 'range', title: 'Line thickness', description: 'Width of the lines between notes, in pixels.', value: 2 },
      { key: 'animationLength', type: 'range', title: 'Animation', description: 'Time to move to another note, in ms; 0 is instant', value: 420 },
    ],
  },
  {
    id: 'md.numen.engines.embeddings',
    name: 'Vector Embeddings',
    settings: [
      { key: 'minChunkLength', type: 'number', title: 'Smallest piece of text to index for meaning', description: '', value: 40 },
      { key: 'chunkTokens', type: 'number', title: 'Longest chunk of a note, in tokens', description: '', value: 256 },
    ],
  },
  {
    id: 'md.numen.agents.numen',
    name: 'Numen Agent',
    settings: [
      { key: 'temperature', type: 'range', title: 'Temperature', description: 'Lower is steadier, higher is more varied', value: 0.7 },
      { key: 'maxTokens', type: 'number', title: 'Max Tokens', description: 'Most tokens one answer may have', value: 4096 },
      { key: 'maxSteps', type: 'number', title: 'Max Steps', description: 'Most model requests one task may make', value: 25 },
    ],
  },
] as const

/** The plans the account server sells: three sizes, by the month and by the year. */
export const PLANS = [
  { id: 'basic-month', quotaBytes: 10 * GB, priceCents: 200, currency: 'USD', period: 'month' },
  { id: 'plus-month', quotaBytes: 100 * GB, priceCents: 500, currency: 'USD', period: 'month' },
  { id: 'pro-month', quotaBytes: 250 * GB, priceCents: 1000, currency: 'USD', period: 'month' },
  { id: 'basic-year', quotaBytes: 10 * GB, priceCents: 1900, currency: 'USD', period: 'year' },
  { id: 'plus-year', quotaBytes: 100 * GB, priceCents: 4800, currency: 'USD', period: 'year' },
  { id: 'pro-year', quotaBytes: 250 * GB, priceCents: 9600, currency: 'USD', period: 'year' },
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
    quotaBytes: phase === 'none' ? 0 : 100 * GB,
    usedBytes: phase === 'none' ? 0 : 12.4 * GB,
    isCanceled,
  }
}

/**
 * What a story starts the phone with; `answers` replace the answers of the plugin service, by method. The computer the
 * phone links with offers the identity of the computer.
 */
export interface PhoneSetup {
  readonly hasIdentity?: boolean
  readonly isBackedUp?: boolean
  readonly subscription?: ReturnType<typeof createSubscription>
  readonly isConnected?: boolean
  readonly answers?: Parameters<typeof createPluginFetch>[0]
  readonly words?: RecoveryWordsApi
  readonly camera?: ScannerCamera
  readonly themes?: ThemeChoice
}

function createPluginSettings() {
  const values: Partial<Record<string, Record<string, unknown>>> = {}
  const transport = createCoreTransport({
    settingsService: {
      getSettings: () => ({
        plugins: DECLARING.map((plugin) => ({
          id: plugin.id,
          name: plugin.name,
          settings: plugin.settings.map(({ value, ...setting }) => ({
            ...setting,
            valueJson: JSON.stringify(values[plugin.id]?.[setting.key] ?? value),
          })),
        })),
      }),
      writeSettings: (request) => {
        for (const { keyPath, value } of request.settings) {
          const [owner = '', key = ''] = keyPath
          values[owner] = { ...values[owner], [key]: JSON.parse(value) as unknown }
        }
        return {}
      },
    },
  })
  return createPluginSettingsApi({ settings: createSettingsRpc(transport) })
}

/** The id of the second synced vault of the phone. */
const RECIPES_ID = 'vault-recipes'

/**
 * The vaults of the phone held in memory: Garden, the one it shows, Recipes and Journal. A vault made or got from the
 * cloud is added under its name; a vault removed from the phone leaves the list, and the open one is refused.
 */
function createPhoneVaults() {
  const vaults: Vault[] = [
    { id: PHONE_VAULT_ID, name: 'Garden' },
    { id: RECIPES_ID, name: 'Recipes' },
    { id: 'vault-journal', name: 'Journal' },
  ]
  const add = (name: string): Promise<Result<string, string>> => {
    const id = `vault-${name.toLowerCase()}`
    vaults.push({ id, name })
    return Promise.resolve(asValue(id))
  }
  let openId = PHONE_VAULT_ID
  const api: VaultApi = {
    getOpenVault: () => {
      const open = vaults.find((one) => one.id === openId)
      return Promise.resolve(open ? asValue(open) : asFailure('no vault is open'))
    },
    listVaults: () => Promise.resolve(asValue([...vaults])),
    listSyncedVaults: () => Promise.resolve(asValue({ away: [], syncingIds: [] })),
    openVault: (id) => {
      openId = id
      return Promise.resolve(asValue(undefined))
    },
    removeVaultCopy: (id) => {
      const index = vaults.findIndex((one) => one.id === id)
      if (id === openId) return Promise.resolve(asFailure(`${vaults[index]?.name ?? id} is the vault the window shows`))
      vaults.splice(index, 1)
      return Promise.resolve(asValue(undefined))
    },
    createVault: add,
    createSyncedVault: (vault) => add(vault.name),
  }
  return { api, vaults }
}

/** The phone of a story, with the APIs the settings screen takes and what a story can change while it runs. */
export async function createSettingsPhone(setup: PhoneSetup = {}) {
  const identity = createIdentityCore({ link: { offeredAccount: COMPUTER_IDENTITY.accountFingerprint } })
  const identityApi = createIdentityApi(identity.rpc)
  if (setup.hasIdentity !== false) await identityApi.createIdentity(RECOVERY_WORDS)
  if (setup.hasIdentity !== false && setup.isBackedUp !== false) {
    await identityApi.backup.confirmWords([1, 2, 3].map((position) => ({ position, word: RECOVERY_WORDS[position - 1] ?? '' })))
  }
  const subscription = setup.subscription ?? createSubscription('active')
  const vaults = createPhoneVaults()
  const plugin = createPluginFetch({
    ListRemoteVaults: () => ({
      vaults: [
        createRemoteVault('Garden', setup.isConnected !== false && vaults.vaults.some((one) => one.name === 'Garden')),
        ...['Recipes', 'Work', 'Reading'].map((name) => createRemoteVault(name, vaults.vaults.some((one) => one.name === name))),
      ],
    }),
    PreviewConnect: { differCount: 0 },
    ConnectVault: {},
    GetSubscription: () => subscription,
    ListPlans: { plans: PLANS },
    ...setup.answers,
  })
  const plugins = createPluginCaller('http://127.0.0.1:41234', 't0ken', plugin.fetch)
  const storage = createMemoryStorage()
  const opened: string[] = []
  const shown: Vault[] = []
  const apis: SettingsApis = {
    identity: identityApi,
    sync: createSyncApi(plugins, SYNC_SERVICE, () => PHONE_VAULT_ID),
    vaults: vaults.api,
    words: setup.words ?? {
      checkScreenLock: () => Promise.resolve({ ok: true, value: undefined }),
      share: () => Promise.resolve({ ok: true, value: undefined }),
      copy: () => Promise.resolve({ ok: true, value: undefined }),
    },
    settings: createPluginSettings(),
    subscription: createSubscriptionApi(plugins, 'test.account.service'),
    search: createSearchSettingsApi(createSearchCore({ settings: { enabled: true } }).clients),
    timer: browserTimer,
    language: useDictationLanguage(storage),
    tabTransition: useTabTransition(storage),
    themes: setup.themes ?? createThemeChoice([]),
    previews: { plex: markRaw(StoryPlexPreview) },
    openLink: (url) => opened.push(url),
    onVaultOpen: (vault) => shown.push(vault),
    legal: { terms: 'https://example.com/terms', privacy: 'https://example.com/privacy' },
    ...(setup.camera === undefined ? {} : { camera: setup.camera }),
  }
  const synced = createWireVault({
    name: 'Garden',
    state: setup.isConnected === false ? 'notConnected' : 'connected',
    lastSyncedAt: '2026-12-21T09:40:00Z',
  })
  const recipes = createWireVault({ id: RECIPES_ID, name: 'Recipes', state: 'connected', lastSyncedAt: '2026-12-21T09:38:00Z' })
  waitForStream(plugin)
    .then((stream) => stream.send(createStatusChange({ vaults: [synced, recipes] })))
    .catch(() => undefined)
  return { apis, opened, shown, plugin, core: identity }
}
