import type { PluginStatus } from '@numen/plugin-loader'
import type { WindowLogClient } from '@/shared/api/clients'
import { getExtension, type ReaderFallback } from './openers'

/** The log the entries go to and the plugin status that names the plugins of a tab kind. */
export interface ReaderFallbackLogDeps {
  readonly logs: Pick<WindowLogClient, 'writeLog'>
  readonly status: Pick<PluginStatus, 'findPluginsOf' | 'getPluginFailure'>
}

/**
 * Records in the application log, as a warning of the window, each file that opens in the reader of
 * its extension where a note editor could take it: the extension of the file and the reason, without
 * the path. For a tab kind with no editor the entry names each enabled plugin that declares the kind
 * and the failure of its last start.
 */
export function createReaderFallbackLog(
  deps: ReaderFallbackLogDeps,
): (path: string, fallback: ReaderFallback) => void {
  const describePlugins = (tabKind: string) =>
    deps.status
      .findPluginsOf((manifest) =>
        (manifest.contributes?.tabKinds ?? []).some((one) => one.kind === tabKind),
      )
      .map((id) => ({ id, failure: deps.status.getPluginFailure(id) ?? null }))

  return (path, fallback) => {
    const extension = getExtension(path)
    deps.logs
      .writeLog({
        level: 'warning',
        source: 'window',
        message: 'Note opened in the reader of its extension',
        properties:
          fallback.reason === 'no-editor'
            ? {
                extension,
                reason: fallback.reason,
                tabKind: fallback.tabKind,
                plugins: describePlugins(fallback.tabKind),
              }
            : { extension, reason: fallback.reason },
      })
      .catch(() => undefined)
  }
}
