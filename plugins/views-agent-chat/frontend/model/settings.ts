/**
 * The settings page of the plugin, opened through the command of the window.
 */
import {
  SETTINGS_OPEN_COMMAND,
  type PluginIdentity,
  type PluginUi,
  formatErrorMessage,
} from '@numen/plugin-sdk'
/** Opens the settings page of the plugin; a window without commands opens nothing. */
export const createSettingsOpener =
  (
    plugin: { readonly identity: Pick<PluginIdentity, 'id'> },
    host: { readonly ui: Pick<PluginUi, 'commands' | 'notices'> },
  ) =>
  (): void => {
    host.ui.commands
      ?.run(SETTINGS_OPEN_COMMAND, undefined, undefined, { plugin: plugin.identity.id })
      .catch((error: unknown) => host.ui.notices.show(formatErrorMessage(error), 'error'))
  }
