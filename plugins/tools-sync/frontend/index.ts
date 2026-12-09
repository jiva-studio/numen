import {
  definePlugin,
  SETTINGS_IDENTITY_PAGE,
  SETTINGS_OPEN_COMMAND,
  type HostServices,
  type PluginContext,
  type DialogHost,
  formatErrorMessage,
} from '@numen/plugin-sdk'
import { accountClient, createSharingClients, statusClient, vaultsClient } from './api/wire'
import { ConfirmDialog, getCurrentDate } from '@numen/ui'
import { createAcceptanceView } from './model/acceptance'
import { createInvitationView } from './model/invitation'
import { GLOBAL_TIMER } from './model/polling'
import { createStatusStore, type StatusStore } from './model/statusStore'
import { createSyncState } from './model/sync'
import { createSyncedFlags } from './model/syncedFlags'
import { finishSync, startSync } from './model/syncVault'
import { createSubscriptionView } from './ui/subscriptionView'
import { createSharesPage } from './ui/sharesPage'
import { registerUnsync } from './ui/unsyncCommand'
import AcceptInvitationDialog from './ui/AcceptInvitationDialog.vue'
import GetVaultDialog from './ui/GetVaultDialog.vue'
import ShareInvitationDialog from './ui/ShareInvitationDialog.vue'
import SyncChoiceDialog from './ui/SyncChoiceDialog.vue'
import { createSyncView } from './ui/syncStatusView'
import { createVaultsView } from './ui/vaultsView'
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
      const view = createInvitationView({
        invitations: clients.shareInvitation,
        shares: clients.folderShares,
        target: { vaultId: getCurrentVault(host), folder: getFolder(note.path) },
        vaultName: host.vault.vaults?.getState().current?.name ?? '',
        timer: GLOBAL_TIMER,
        now: getCurrentDate,
        close: () => {
          view.stop()
          dialog.close()
        },
      })
      const dialog = dialogs.open({ component: ShareInvitationDialog, props: { state: view } })
      view.start().catch(view.fail)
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
      const view = createAcceptanceView({
        client: clients.acceptInvitation,
        timer: GLOBAL_TIMER,
        close: () => {
          view.stop()
          dialog.close()
        },
      })
      const dialog = dialogs.open({ component: AcceptInvitationDialog, props: { view } })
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

const registerSync = (
  plugin: PluginContext,
  host: HostServices,
  refreshStatus: () => void,
): (() => Promise<void>) => {
  const show = (failure: unknown): void => host.ui.notices.show(getFailureText(failure), 'error')
  const choose = (vaultId: string, name: string, remoteId: string): void => {
    const dialogs = host.ui.dialogs
    if (dialogs === undefined) return
    const connect = (id: string): void => {
      finishSync(vaultsClient, vaultId, id)
        .then(() => {
          host.ui.notices.show(words.syncStarted)
          refreshStatus()
        })
        .catch(show)
    }
    const dialog = dialogs.open({
      component: SyncChoiceDialog,
      props: {
        name,
        onUse: () => {
          dialog.close()
          connectCloudCopy(dialogs, { vaultId, name, remoteId }, () => connect(remoteId)).catch(
            show,
          )
        },
        onSend: () => {
          dialog.close()
          connect('')
        },
        onCancel: () => dialog.close(),
      },
    })
  }
  const sync = async (): Promise<void> => {
    const vaultId = getCurrentVault(host)
    try {
      host.work.logs
        ?.write({
          level: 'debug',
          message: 'Sync this vault was chosen',
          properties: { vault: vaultId },
        })
        .catch(() => undefined)
      const outcome = await startSync(vaultsClient, vaultId)
      if (outcome.kind === 'choose') choose(vaultId, outcome.name, outcome.remoteId)
      else host.ui.notices.show(getOutcomeText(outcome.kind))
      refreshStatus()
    } catch (failure) {
      show(failure)
    }
  }
  plugin.register.addCommand({ id: SYNC_COMMAND, handler: sync })
  return sync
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
  plugin.register.addSettingsView({
    id: VAULTS_VIEW,
    component: createVaultsView(host, status),
  })
  const sharing = __NUMEN_SHARING__ ? registerSharing(plugin, host, openIdentity) : undefined
  plugin.register.addSettingsView({
    id: SUBSCRIPTION_VIEW,
    component: createSubscriptionView(
      plugin,
      host,
      accountClient,
      createSettingsOpener(host, { plugin: plugin.identity.id }),
    ),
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
  const sync = registerSync(plugin, host, status.refresh)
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
  plugin.identity.subscriptions.push({ dispose: () => status.stop() })
  plugin.identity.subscriptions.push({ dispose: () => flagSync.stop() })
  status.start()
}

export default definePlugin({
  activate,
})
