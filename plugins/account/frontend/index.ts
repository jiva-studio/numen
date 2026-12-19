import {
  definePlugin,
  formatErrorMessage,
  SETTINGS_OPEN_COMMAND,
  type HostServices,
  type PluginContext,
} from '@numen/plugin-sdk'
import { accountClient } from './account'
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

export const activate = (plugin: PluginContext, host: HostServices): void => {
  plugin.register.addSettingsView({
    id: SUBSCRIPTION_VIEW,
    component: createSubscriptionView(plugin, host, {
      accountClient,
      openSettings: createSettingsOpener(host, { plugin: plugin.identity.id }),
    }),
  })
}

export default definePlugin({
  activate,
})
