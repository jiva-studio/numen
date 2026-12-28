import type { chathistory } from '@numen/plugin-sdk/contracts'
import { getPluginText } from '@numen/plugin-host'
import type { PluginFailure } from '@/shared/api/pluginService'

/** The failure with its message in the language of the application, from the locale files of the plugin that serves `service`. */
export const translateFailure = (
  service: string,
  { code, message, params }: PluginFailure,
): chathistory.HistoryError => ({ code, message: getPluginText(service, message, params ?? {}) })
