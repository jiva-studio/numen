/**
 * The title of a tab kind, which the manifest of its plugin declares.
 */
import { getTabKindTitleKey, type Manifest } from '@numen/core-client'
import { getManifestText } from '../manifestTexts'

/** The title the manifest declares for the tab kind, in the language of the window when it is read; empty where it declares none. */
export const createKindTitleReader = (
  pluginId: string,
  manifest: Manifest | undefined,
  kind: string,
): (() => string) => {
  const title = manifest?.contributes?.tabKinds.find((one) => one.kind === kind)?.title ?? ''
  return () => getManifestText(pluginId, getTabKindTitleKey(kind), title)
}
