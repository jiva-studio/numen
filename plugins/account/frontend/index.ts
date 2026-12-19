import {
  definePlugin,
  formatErrorMessage,
  SETTINGS_IDENTITY_PAGE,
  SETTINGS_OPEN_COMMAND,
  type HostServices,
  type PluginContext,
} from '@numen/plugin-sdk'
import { accountClient } from './account'
import { BackupGateDialog, createBackupGate } from './identity'
import { createSubscriptionView } from './ui/subscriptionView'

export const SUBSCRIPTION_VIEW = 'subscription'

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

const createRequireBackup = (
  host: HostServices,
): ((action: () => Promise<unknown>) => Promise<void>) =>
  createBackupGate({
    getOrCreate: () => accountClient.getOrCreateIdentity(),
    isBackedUp: () => accountClient.isBackedUp(),
    openBackup: (way) =>
      createSettingsOpener(host, { page: SETTINGS_IDENTITY_PAGE, setting: `backup.${way}` })?.(),
    openIdentity: () => createSettingsOpener(host, { page: SETTINGS_IDENTITY_PAGE })?.(),
    openDialog: (view) => {
      const dialog = host.ui.dialogs?.open({ component: BackupGateDialog, props: { ...view } })
      return () => dialog?.close()
    },
    describe: formatErrorMessage,
    wait: (ms) => new Promise((resolve) => setTimeout(resolve, ms)),
  })

export const activate = (plugin: PluginContext, host: HostServices): void => {
  plugin.register.addSettingsView({
    id: SUBSCRIPTION_VIEW,
    component: createSubscriptionView(plugin, host, {
      accountClient,
      requireBackup: createRequireBackup(host),
      openSettings: createSettingsOpener(host, { plugin: plugin.identity.id }),
    }),
  })
}

export default definePlugin({
  activate,
})
