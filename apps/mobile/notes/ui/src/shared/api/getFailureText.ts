import { getPluginText } from '@numen/plugin-host'
import type { PluginFailure } from './pluginService'

/** Returns the sentence of the failure in the language of the application, from the locale files of the plugin that serves `service`. */
export const getFailureText = (service: string, { message, params }: PluginFailure): string =>
  getPluginText(service, message, params ?? {})
