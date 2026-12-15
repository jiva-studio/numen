import { createPluginLoader } from '@numen/plugin-loader'
import type { PhonePluginHost } from './createPhonePluginHost'

/** How the loader reaches the files of a plugin; the page package serves them where none is given. */
type PluginFiles = Pick<Parameters<typeof createPluginLoader>[0], 'fetch' | 'importModule'>

/** Loads and activates each plugin of `ids` from the files of the page package. */
export async function startPhonePlugins(
  phone: PhonePluginHost,
  ids: readonly string[],
  files: PluginFiles = {},
): Promise<void> {
  const loader = createPluginLoader({
    host: phone.host,
    styles: phone.styles,
    onError: phone.onError,
    ...files,
  })
  await loader.trackPlugins(ids)
  await loader.start()
  for (const id of ids) await loader.activation.startPlugin(id)
}

/** The ids of the plugins the build put into the page package. */
export function readShippedPluginIds(): readonly string[] {
  const listed: unknown = import.meta.env.VITE_NUMEN_PLUGINS
  if (typeof listed !== 'string') return []
  const ids: unknown = JSON.parse(listed)
  return Array.isArray(ids) ? ids.filter((id): id is string => typeof id === 'string') : []
}
