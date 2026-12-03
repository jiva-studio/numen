/**
 * The settings page of the plugin, opened through the command of the window.
 */
import {
  SETTINGS_OPEN_COMMAND,
  type CommandsHost,
  type NoticeHost,
  type PluginIdentity,
  formatErrorMessage,
} from '@numen/plugin-sdk'

/** The host services the settings page is opened with. */
export interface SettingsOpenerHost {
  readonly commands?: Pick<CommandsHost, 'run'> | undefined
  readonly notices: Pick<NoticeHost, 'show'>
}

/** Opens the settings page of the plugin; a window without commands opens nothing. */
export const createSettingsOpener =
  (plugin: { readonly identity: Pick<PluginIdentity, 'id'> }, host: SettingsOpenerHost) =>
  (): void => {
    host.commands
      ?.run(SETTINGS_OPEN_COMMAND, undefined, undefined, { plugin: plugin.identity.id })
      .catch((error: unknown) => host.notices.show(formatErrorMessage(error), 'error'))
  }
