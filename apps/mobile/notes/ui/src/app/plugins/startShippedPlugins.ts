import type { PluginSettingsApi } from '@/entities/plugin-settings'
import type { PhonePluginHost } from './createPhonePluginHost'
import { startPhonePlugins, type PhonePluginLoader } from './startPhonePlugins'

function getShippedPlugins(): readonly string[] {
  return JSON.parse(String(import.meta.env.VITE_NUMEN_PLUGINS ?? '[]')) as readonly string[]
}

/** Starts the plugins the page package ships, once the settings they read are known. */
export async function startShippedPlugins(
  phone: PhonePluginHost,
  settings: PluginSettingsApi,
): Promise<PhonePluginLoader> {
  await settings.read()
  return startPhonePlugins(phone, getShippedPlugins())
}
