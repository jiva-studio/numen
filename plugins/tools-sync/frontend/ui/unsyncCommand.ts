import { formatErrorMessage } from '@numen/plugin-sdk'
import type { PluginRegistrations, PluginUi, PluginVault } from '@numen/plugin-sdk'
import type { ReceivedSharesClient } from '../api/shares'
import type { VaultsClient } from '../api/vaults'
import { WORDS as words } from '../words'
import EndSyncDialog from './EndSyncDialog.vue'

interface UnsyncHost {
  readonly ui: Pick<PluginUi, 'notices' | 'dialogs'>
  readonly vault: PluginVault
}

const getCurrentVault = (host: UnsyncHost): string =>
  host.vault.vaults?.getState().current?.id ?? ''

/**
 * Registers the command that ends the sync of the vault the file tree shows: it asks first, a synced vault stops
 * syncing and, given the client of received shares, a received folder is left; any other vault gets a notice that
 * it is not synced. The files stay. onEnded runs once the sync of the vault ended.
 */
export const registerUnsync = (
  plugin: { readonly register: Pick<PluginRegistrations, 'addCommand'> },
  host: UnsyncHost,
  clients: { vaults: VaultsClient; shareInbox: ReceivedSharesClient | undefined },
  onEnded: () => void = () => undefined,
): void => {
  const { vaults: vaultsClient, shareInbox: shareInboxClient } = clients
  const show = (failure: unknown): void =>
    host.ui.notices.show(formatErrorMessage(failure), 'error')
  const ask = (
    kind: 'stop' | 'leave',
    name: string,
    end: (deleteCloudCopy: boolean) => Promise<void>,
  ): void => {
    const dialogs = host.ui.dialogs
    if (dialogs === undefined) return
    const dialog = dialogs.open({
      component: EndSyncDialog,
      props: {
        kind,
        name,
        onConfirm: (deleteCloudCopy: boolean) => {
          dialog.close()
          end(deleteCloudCopy).then(onEnded, show)
        },
        onCancel: () => dialog.close(),
      },
    })
  }
  plugin.register.addCommand({
    id: 'vault.stopSync',
    handler: async () => {
      const vaultId = getCurrentVault(host)
      try {
        const vault = (await vaultsClient.listVaults()).vaults.find((one) => one.id === vaultId)
        if (vault?.state === 'connected') {
          ask('stop', vault.name, (deleteCloudCopy) =>
            vaultsClient.stopSyncingVault({ vaultId, deleteCloudCopy }),
          )
        } else if (vault?.state === 'received' && shareInboxClient !== undefined) {
          ask('leave', vault.name, () => shareInboxClient.leaveShare({ vaultId }))
        } else host.ui.notices.show(words.notSyncedHere)
      } catch (failure) {
        show(failure)
      }
    },
  })
}
