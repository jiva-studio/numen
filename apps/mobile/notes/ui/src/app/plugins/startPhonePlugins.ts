import { createPluginLoader } from '@numen/plugin-host'
import type { PhonePluginHost } from './createPhonePluginHost'

/** How the loader reaches the files of a plugin; the page package serves them where none is given. */
type PluginFiles = Pick<Parameters<typeof createPluginLoader>[0], 'fetch' | 'importModule'>

/** The loader of the plugins of the phone; its close deactivates them. */
export type PhonePluginLoader = ReturnType<typeof createPluginLoader>

async function activatePlugins(loader: PhonePluginLoader, ids: readonly string[]): Promise<void> {
  for (const id of ids) await loader.activation.startPlugin(id)
}

/** Loads and activates each plugin of `ids` from the files of the page package, and returns their loader. */
export async function startPhonePlugins(
  phone: PhonePluginHost,
  ids: readonly string[],
  files: PluginFiles = {},
): Promise<PhonePluginLoader> {
  const loader = createPluginLoader({
    host: phone.host,
    status: phone.loading.status,
    styles: phone.styles,
    onError: phone.onError,
    ...files,
  })
  await loader.trackPlugins(ids)
  await loader.start()
  const enabled = ids.filter((id) => phone.loading.status.state.isEnabled(id))
  await activatePlugins(loader, enabled)
  return loader
}
