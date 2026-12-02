import { formatErrorMessage } from '@numen/plugin-sdk'
import type { PluginRegistrations, PluginUi, PluginVault } from '@numen/plugin-sdk'
import type { ReceivedSharesClient } from '../api/shares'
import type { VaultsClient } from '../api/vaults'
import { WORDS as words } from '../words'
import EndSyncDialog from './EndSyncDialog.vue'

interface UnsyncHost {
  readonly ui: Pick<PluginUi, 'notices' | 'dialogs'>
  readonly vault: Pick<PluginVault, 'vaults'>
}

const getCurrentVault = (host: UnsyncHost): string =>
  host.vault.vaults?.getState().current?.id ?? ''

/**
 * Registers the command that ends the sync of the vault the file tree shows: it asks first, a synced vault stops
 * syncing and a received folder is left, and any other vault gets a notice that it is not synced. The files stay.
 */
export const registerUnsync = (
  plugin: { readonly register: Pick<PluginRegistrations, 'command'> },
  host: UnsyncHost,
  clients: { vaults: VaultsClient; shareInbox: ReceivedSharesClient },
): void => {
  const { vaults: vaultsClient, shareInbox: shareInboxClient } = clients
  const show = (failure: unknown): void =>
    host.ui.notices.show(formatErrorMessage(failure), 'error')
  const ask = (kind: 'stop' | 'leave', vaultId: string, name: string): void => {
    const dialogs = host.ui.dialogs
    if (dialogs === undefined) return
    const end = (deleteCloudCopy: boolean): Promise<void> =>
      kind === 'stop'
        ? vaultsClient.stopSyncingVault({ vaultId, deleteCloudCopy })
        : shareInboxClient.leaveShare({ vaultId })
    const dialog = dialogs.open({
      component: EndSyncDialog,
      props: {
        kind,
        name,
        onConfirm: (deleteCloudCopy: boolean) => {
          dialog.close()
          end(deleteCloudCopy).catch(show)
        },
        onCancel: () => dialog.close(),
      },
    })
  }
  plugin.register.command({
    id: 'vault.stopSync',
    handler: async () => {
      const vaultId = getCurrentVault(host)
      try {
        const vault = (await vaultsClient.listVaults()).vaults.find((one) => one.id === vaultId)
        if (vault?.state === 'connected') ask('stop', vaultId, vault.name)
        else if (vault?.state === 'received') ask('leave', vaultId, vault.name)
        else host.ui.notices.show(words.notSyncedHere)
      } catch (failure) {
        show(failure)
      }
    },
  })
}
