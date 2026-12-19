import {
  definePlugin,
  SETTINGS_IDENTITY_PAGE,
  SETTINGS_OPEN_COMMAND,
  type HostServices,
  type PluginContext,
  type DialogHost,
  formatErrorMessage,
} from '@numen/plugin-sdk'
import { ConfirmDialog, getCurrentDate, reportFailure } from '@numen/ui'
import { accountClient } from './account'
import { BackupGateDialog, createBackupGate } from './identity'
import { GLOBAL_TIMER } from './api/polling'
import { createAcceptDialog, createShareDialog, createSharingClients } from './shares'
import { canSendChanges, subscriptionClient } from './subscription'
import { createSharesPage } from './ui/sharesPage'
import { createSubscriptionView } from './ui/subscriptionView'
import { registerUnsync } from './ui/unsyncCommand'
import { createVaultsView } from './ui/vaultsView'
import {
  createStatusStore,
  createSyncState,
  createSyncedFlags,
  createSyncView,
  finishSync,
  followCatalogChanges,
  GetVaultDialog,
  getSyncChoice,
  SEND_AS_NEW,
  startSync,
  statusClient,
  vaultsClient,
  type RemoteVault,
  type StatusStore,
} from './vaults'
import { WORDS as words } from './words'
import './styles.css'

declare const __NUMEN_SHARING__: boolean

export const SYNC_VIEW = 'sync'
export const VAULTS_VIEW = 'vaults'
export const SUBSCRIPTION_VIEW = 'subscription'
const SHARES_VIEW = 'shares'
const SHARE_COMMAND = 'share.open'
export const SYNC_COMMAND = 'vault.sync'

const ACCEPT_COMMAND = 'share.accept'
export const CLOUD_COMMAND = 'vault.fromCloud'

const createSettingsOpener = (
  host: Pick<HostServices, 'ui'>,
  values: Readonly<Record<string, string>>,
): (() => void) | undefined => {
  const commands = host.ui.commands
  if (commands === undefined) return undefined
  return () => {
    commands
      .run(SETTINGS_OPEN_COMMAND, undefined, undefined, values)
      .catch((error: unknown) => host.ui.notices.show(formatErrorMessage(error), 'error'))
  }
}

const getCurrentVault = (host: HostServices): string =>
  host.vault.vaults?.getState().current?.id ?? ''

const getFolder = (path: string): string => {
  const trimmed = path.replace(/^\/+|\/+$/g, '')
  return trimmed === '.' ? '' : trimmed
}

type SharingClients = ReturnType<typeof createSharingClients>

const registerShare = (
  plugin: PluginContext,
  host: HostServices,
  clients: SharingClients,
): void => {
  plugin.register.addCommand({
    id: SHARE_COMMAND,
    handler: (note) => {
      const dialogs = host.ui.dialogs
      if (dialogs === undefined) return Promise.resolve()
      const component = createShareDialog({
        invitations: clients.shareInvitation,
        shares: clients.folderShares,
        target: { vaultId: getCurrentVault(host), folder: getFolder(note.path) },
        vaultName: host.vault.vaults?.getState().current?.name ?? '',
        timer: GLOBAL_TIMER,
        now: getCurrentDate,
        close: () => dialog.close(),
      })
      const dialog = dialogs.open({ component })
      return Promise.resolve()
    },
  })
}

const registerAccept = (
  plugin: PluginContext,
  host: HostServices,
  clients: SharingClients,
): void => {
  plugin.register.addCommand({
    id: ACCEPT_COMMAND,
    handler: () => {
      const dialogs = host.ui.dialogs
      if (dialogs === undefined) return Promise.resolve()
      const component = createAcceptDialog({
        client: clients.acceptInvitation,
        timer: GLOBAL_TIMER,
        close: () => dialog.close(),
      })
      const dialog = dialogs.open({ component })
      return Promise.resolve()
    },
  })
}

const registerSharing = (
  plugin: PluginContext,
  host: HostServices,
  openIdentity: (() => void) | undefined,
): SharingClients => {
  const clients = createSharingClients()
  plugin.register.addSettingsView({
    id: SHARES_VIEW,
    component: createSharesPage({
      given: clients.folderShares,
      received: clients.shareInbox,
      openIdentity,
    }),
  })
  registerShare(plugin, host, clients)
  registerAccept(plugin, host, clients)
  return clients
}

const registerCloudVault = (
  plugin: PluginContext,
  host: HostServices,
  store: StatusStore,
): void => {
  plugin.register.addCommand({
    id: CLOUD_COMMAND,
    handler: () => {
      const dialog = host.ui.dialogs?.open({
        component: GetVaultDialog,
        props: { store, onClose: () => dialog?.close() },
      })
      return Promise.resolve()
    },
  })
}

const getFailureText = (failure: unknown): string => {
  const text = formatErrorMessage(failure)
  return text.trim() === '' ? words.syncFailed : text
}

const getOutcomeText = (kind: 'synced' | 'already'): string =>
  kind === 'synced' ? words.syncStarted : words.syncedAlready

const connectCloudCopy = async (
  dialogs: DialogHost,
  choice: { readonly vaultId: string; readonly name: string; readonly remoteId: string },
  connect: () => void,
): Promise<void> => {
  const { differCount } = await vaultsClient.getConnectPreview({
    vaultId: choice.vaultId,
    remoteId: choice.remoteId,
  })
  if (differCount === 0) {
    connect()
    return
  }
  const question = dialogs.open({
    component: ConfirmDialog,
    props: {
      label: words.syncVaultTitle(choice.name),
      text: words.notesDiffer(differCount),
      closeLabel: words.closeDialog,
      confirmText: words.useCloudCopy,
      cancelText: words.cancel,
      onConfirm: () => {
        question.close()
        connect()
      },
      onCancel: () => question.close(),
    },
  })
}

type RequireBackup = (action: () => Promise<unknown>) => Promise<void>

const createRequireBackup = (
  host: HostServices,
  openIdentity: (() => void) | undefined,
): RequireBackup =>
  createBackupGate({
    getOrCreate: () => accountClient.getOrCreateIdentity(),
    isBackedUp: () => accountClient.isBackedUp(),
    openBackup: (way) =>
      createSettingsOpener(host, { page: SETTINGS_IDENTITY_PAGE, setting: `backup.${way}` })?.(),
    openIdentity: () => openIdentity?.(),
    openDialog: (view) => {
      const dialog = host.ui.dialogs?.open({ component: BackupGateDialog, props: { ...view } })
      return () => dialog?.close()
    },
    describe: getFailureText,
    wait: (ms) => new Promise((resolve) => setTimeout(resolve, ms)),
  })
const registerSync = (
  plugin: PluginContext,
  host: HostServices,
  actions: {
    readonly refreshStatus: () => void
    readonly openPlans: (() => void) | undefined
    readonly requireBackup: RequireBackup
  },
): (() => Promise<void>) => {
  const { refreshStatus, openPlans, requireBackup } = actions
  const show = (failure: unknown): void => host.ui.notices.show(getFailureText(failure), 'error')
  const choose = async (
    vaultId: string,
    name: string,
    cloud: readonly RemoteVault[],
  ): Promise<void> => {
    const { dialogs, picker } = host.ui
    if (dialogs === undefined || picker === undefined) return
    const connect = (id: string): void => {
      finishSync(vaultsClient, vaultId, id)
        .then(() => {
          host.ui.notices.show(words.syncStarted)
          refreshStatus()
        })
        .catch(show)
    }
    const answer = await picker.selectOption(getSyncChoice(name, cloud))
    const picked = cloud.find((one) => one.remoteId === answer)
    if (picked !== undefined) {
      const { remoteId } = picked
      await connectCloudCopy(dialogs, { vaultId, name, remoteId }, () => connect(remoteId))
    } else if (answer === SEND_AS_NEW) connect('')
  }
  const sync = async (vaultId: string): Promise<void> => {
    try {
      host.work.logs
        ?.write({
          level: 'debug',
          message: 'Sync this vault was chosen',
          properties: { vault: vaultId },
        })
        .catch(() => undefined)
      const outcome = await startSync(vaultsClient, vaultId, async () =>
        canSendChanges((await subscriptionClient.getSubscription()).phase),
      )
      refreshStatus()
      if (outcome.kind === 'noPlan') openPlans?.()
      else if (outcome.kind === 'choose') {
        await choose(vaultId, outcome.name, outcome.cloud)
      } else host.ui.notices.show(getOutcomeText(outcome.kind))
    } catch (failure) {
      show(failure)
    }
  }
  const syncAfterBackup = (): Promise<void> => {
    const vaultId = getCurrentVault(host)
    return requireBackup(() => sync(vaultId)).catch(show)
  }
  plugin.register.addCommand({ id: SYNC_COMMAND, handler: syncAfterBackup })
  return syncAfterBackup
}

export const activate = (plugin: PluginContext, host: HostServices): void => {
  const status = createStatusStore({ client: statusClient })
  const state = createSyncState(status)
  plugin.register.addSlotView({ id: SYNC_VIEW, component: createSyncView(state) })
  state.setResolveAction((vaultId, pauseId, choice) =>
    vaultsClient
      .resolveDeletions({ vaultId, pauseId, choice })
      .then(status.refresh)
      .catch((failure: unknown) => host.ui.notices.show(getFailureText(failure), 'error')),
  )
  const openIdentity = createSettingsOpener(host, { page: SETTINGS_IDENTITY_PAGE })
  const requireBackup = createRequireBackup(host, openIdentity)
  plugin.register.addSettingsView({
    id: VAULTS_VIEW,
    component: createVaultsView(host, status),
  })
  const sharing = __NUMEN_SHARING__ ? registerSharing(plugin, host, openIdentity) : undefined
  plugin.register.addSettingsView({
    id: SUBSCRIPTION_VIEW,
    component: createSubscriptionView(plugin, host, {
      accountClient,
      syncStatus: status,
      requireBackup,
      openSettings: createSettingsOpener(host, { plugin: plugin.identity.id }),
    }),
  })
  const flags = host.ui.vaultFlags
  if (flags === undefined) throw new Error('the window gives no vault flags')
  const flagSync = createSyncedFlags({
    store: status,
    flags,
    onVaultsChange: (listener) => {
      const watching = host.vault.vaults?.watch(listener)
      return () => watching?.dispose()
    },
    getVaultIds: () => host.vault.vaults?.getState().vaults.map((one) => one.id) ?? [],
    onIdentityChange: () => host.events.emitVaultChange({}),
  })
  const sync = registerSync(plugin, host, {
    refreshStatus: status.refresh,
    openPlans: openIdentity,
    requireBackup,
  })
  state.currentVault.setSyncAction(sync)
  const watched = host.vault.vaults?.watch((vaults) => state.currentVault.set(vaults.current))
  if (watched !== undefined) plugin.identity.subscriptions.push(watched)
  registerUnsync(
    plugin,
    host,
    { vaults: vaultsClient, shareInbox: sharing?.shareInbox },
    status.refresh,
  )
  registerCloudVault(plugin, host, status)
  const stopCatalog = followCatalogChanges({
    store: status,
    vaults: host.vault.vaults,
    onFailure: reportFailure,
  })
  plugin.identity.subscriptions.push({ dispose: stopCatalog })
  plugin.identity.subscriptions.push({ dispose: () => status.stop() })
  plugin.identity.subscriptions.push({ dispose: () => flagSync.stop() })
  status.start()
}

export default definePlugin({
  activate,
})
